package bridge

import (
	"errors"
	"path/filepath"
	"sync"
	"time"
)

// VideoThumbnailAttempt is a redacted result for one provider pipeline run.
// It intentionally contains no media path, URL, command line, or process output.
type VideoThumbnailAttempt struct {
	AtMS              int64  `json:"at_ms"`
	Container         string `json:"container"`
	PreferredProvider string `json:"preferred_provider"`
	FinalProvider     string `json:"final_provider"`
	Status            string `json:"status"`
	FallbackReason    string `json:"fallback_reason,omitempty"`
	NativeDurationMS  int64  `json:"native_duration_ms"`
	FFmpegDurationMS  int64  `json:"ffmpeg_duration_ms"`
	TotalDurationMS   int64  `json:"total_duration_ms"`
	OutputBytes       int64  `json:"output_bytes"`
}

// VideoThumbnailDiagnostics is process-lifetime thumbnail provider telemetry.
// It is deliberately in memory and bounded; it is not historical persistence.
type VideoThumbnailDiagnostics struct {
	FFmpegAvailable bool                    `json:"ffmpeg_available"`
	NativeAttempts  int64                   `json:"native_attempts"`
	NativeSuccesses int64                   `json:"native_successes"`
	Fallbacks       int64                   `json:"fallbacks"`
	FFmpegAttempts  int64                   `json:"ffmpeg_attempts"`
	FFmpegSuccesses int64                   `json:"ffmpeg_successes"`
	Failures        int64                   `json:"failures"`
	Cancellations   int64                   `json:"cancellations"`
	Recent          []VideoThumbnailAttempt `json:"recent"`
}

type thumbnailTrace struct {
	atMS              int64
	container         string
	preferredProvider string
	finalProvider     string
	status            string
	fallbackReason    string
	nativeDurationMS  int64
	ffmpegDurationMS  int64
	outputBytes       int64
	nativeAttempted   bool
	nativeSucceeded   bool
	ffmpegAttempted   bool
	ffmpegSucceeded   bool
	canceled          bool
}

type thumbnailDiagnostics struct {
	mu     sync.Mutex
	value  VideoThumbnailDiagnostics
	recent []VideoThumbnailAttempt
}

func (d *thumbnailDiagnostics) record(trace thumbnailTrace) {
	if d == nil || (!trace.nativeAttempted && !trace.ffmpegAttempted) {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if trace.nativeAttempted {
		d.value.NativeAttempts++
	}
	if trace.nativeSucceeded {
		d.value.NativeSuccesses++
	}
	if trace.ffmpegAttempted {
		d.value.FFmpegAttempts++
		if trace.nativeAttempted {
			d.value.Fallbacks++
		}
	}
	if trace.ffmpegSucceeded {
		d.value.FFmpegSuccesses++
	}
	if trace.canceled {
		d.value.Cancellations++
	} else if trace.status == "failed" {
		d.value.Failures++
	}
	attempt := VideoThumbnailAttempt{
		AtMS: trace.atMS, Container: trace.container,
		PreferredProvider: trace.preferredProvider, FinalProvider: trace.finalProvider,
		Status: trace.status, FallbackReason: trace.fallbackReason,
		NativeDurationMS: trace.nativeDurationMS, FFmpegDurationMS: trace.ffmpegDurationMS,
		TotalDurationMS: time.Now().UnixMilli() - trace.atMS, OutputBytes: trace.outputBytes,
	}
	d.recent = append(d.recent, attempt)
	if len(d.recent) > 32 {
		d.recent = d.recent[len(d.recent)-32:]
	}
	d.value.Recent = append([]VideoThumbnailAttempt(nil), d.recent...)
}

func (d *thumbnailDiagnostics) snapshot(ffmpegAvailable bool) VideoThumbnailDiagnostics {
	if d == nil {
		return VideoThumbnailDiagnostics{FFmpegAvailable: ffmpegAvailable}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	value := d.value
	value.FFmpegAvailable = ffmpegAvailable
	value.Recent = append([]VideoThumbnailAttempt(nil), d.recent...)
	return value
}

func thumbnailProviderName(provider videoThumbnailProvider) string {
	if provider == nil {
		return "none"
	}
	return provider.name()
}

func thumbnailContainer(path string) string {
	ext := filepath.Ext(path)
	if len(ext) > 0 {
		return ext[1:]
	}
	return "unknown"
}

func thumbnailFallbackReason(err error) string {
	if errors.Is(err, errNativeThumbnailUnsupported) {
		return "native_unsupported"
	}
	if errors.Is(err, errThumbnailUnavailable) {
		return "provider_unavailable"
	}
	return "provider_error"
}

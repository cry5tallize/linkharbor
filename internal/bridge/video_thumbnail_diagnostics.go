package bridge

import (
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// VideoThumbnailAttempt is a redacted result for one provider pipeline run.
// It intentionally contains no media path, URL, command line, or process output.
type VideoThumbnailAttempt struct {
	AtMS              int64  `json:"at_ms"`
	Container         string `json:"container"`
	Codec             string `json:"codec,omitempty"`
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
	FFmpegAvailable         bool                    `json:"ffmpeg_available"`
	FFmpegVersion           string                  `json:"ffmpeg_version,omitempty"`
	NativeAttempts          int64                   `json:"native_attempts"`
	NativeSuccesses         int64                   `json:"native_successes"`
	NativeAverageDurationMS int64                   `json:"native_average_duration_ms"`
	Fallbacks               int64                   `json:"fallbacks"`
	FFmpegAttempts          int64                   `json:"ffmpeg_attempts"`
	FFmpegSuccesses         int64                   `json:"ffmpeg_successes"`
	FFmpegAverageDurationMS int64                   `json:"ffmpeg_average_duration_ms"`
	LastTotalDurationMS     int64                   `json:"last_total_duration_ms"`
	Failures                int64                   `json:"failures"`
	Cancellations           int64                   `json:"cancellations"`
	Recent                  []VideoThumbnailAttempt `json:"recent"`
}

type thumbnailTrace struct {
	atMS              int64
	container         string
	codec             string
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
	mu                    sync.Mutex
	value                 VideoThumbnailDiagnostics
	recent                []VideoThumbnailAttempt
	nativeDurationTotalMS int64
	ffmpegDurationTotalMS int64
}

func (d *thumbnailDiagnostics) record(trace thumbnailTrace) {
	if d == nil || (!trace.nativeAttempted && !trace.ffmpegAttempted) {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if trace.nativeAttempted {
		d.value.NativeAttempts++
		d.nativeDurationTotalMS += trace.nativeDurationMS
		d.value.NativeAverageDurationMS = d.nativeDurationTotalMS / d.value.NativeAttempts
	}
	if trace.nativeSucceeded {
		d.value.NativeSuccesses++
	}
	if trace.ffmpegAttempted {
		d.value.FFmpegAttempts++
		d.ffmpegDurationTotalMS += trace.ffmpegDurationMS
		d.value.FFmpegAverageDurationMS = d.ffmpegDurationTotalMS / d.value.FFmpegAttempts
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
	totalDurationMS := time.Now().UnixMilli() - trace.atMS
	d.value.LastTotalDurationMS = totalDurationMS
	attempt := VideoThumbnailAttempt{
		AtMS: trace.atMS, Container: trace.container, Codec: trace.codec,
		PreferredProvider: trace.preferredProvider, FinalProvider: trace.finalProvider,
		Status: trace.status, FallbackReason: trace.fallbackReason,
		NativeDurationMS: trace.nativeDurationMS, FFmpegDurationMS: trace.ffmpegDurationMS,
		TotalDurationMS: totalDurationMS, OutputBytes: trace.outputBytes,
	}
	d.recent = append(d.recent, attempt)
	if len(d.recent) > 32 {
		d.recent = d.recent[len(d.recent)-32:]
	}
	d.value.Recent = append([]VideoThumbnailAttempt(nil), d.recent...)
}

func (d *thumbnailDiagnostics) snapshot(ffmpegAvailable bool, ffmpegVersion string) VideoThumbnailDiagnostics {
	if d == nil {
		return VideoThumbnailDiagnostics{FFmpegAvailable: ffmpegAvailable, FFmpegVersion: ffmpegVersion}
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	value := d.value
	value.FFmpegAvailable = ffmpegAvailable
	value.FFmpegVersion = ffmpegVersion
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
		message := strings.ToLower(err.Error())
		switch {
		case strings.Contains(message, "no moov"), strings.Contains(message, "no video track"), strings.Contains(message, "no video samples"):
			return "container_unsupported"
		case strings.Contains(message, "unsupported video sample entry"), strings.Contains(message, "empty avcc"), strings.Contains(message, "empty hvcc"):
			return "codec_or_parameters"
		case strings.Contains(message, "sample exceeds limit"):
			return "sample_limit"
		case strings.Contains(message, "no sync sample"):
			return "frame_unsupported"
		default:
			return "native_unsupported"
		}
	}
	if errors.Is(err, errThumbnailUnavailable) {
		return "provider_unavailable"
	}
	return "provider_error"
}

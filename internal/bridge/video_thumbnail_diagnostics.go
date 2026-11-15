package bridge

import (
	"crypto/rand"
	"errors"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/cry5tallize/linkharbor/internal/modules/thumbnailmetrics"
)

type VideoThumbnailAttempt = thumbnailmetrics.Attempt

type VideoThumbnailSummary struct {
	Attempts                int64                   `json:"attempts"`
	NativeAttempts          int64                   `json:"native_attempts"`
	NativeSuccesses         int64                   `json:"native_successes"`
	NativeAverageDurationMS float64                 `json:"native_average_duration_ms"`
	Fallbacks               int64                   `json:"fallbacks"`
	FFmpegAttempts          int64                   `json:"ffmpeg_attempts"`
	FFmpegSuccesses         int64                   `json:"ffmpeg_successes"`
	FFmpegAverageDurationMS float64                 `json:"ffmpeg_average_duration_ms"`
	LastTotalDurationMS     float64                 `json:"last_total_duration_ms"`
	Failures                int64                   `json:"failures"`
	Cancellations           int64                   `json:"cancellations"`
	Recent                  []VideoThumbnailAttempt `json:"recent"`
	H264Attempts            int64                   `json:"h264_attempts"`
	H265Attempts            int64                   `json:"h265_attempts"`
	CodecStatsSinceMS       int64                   `json:"codec_stats_since_ms"`
}

type VideoThumbnailDiagnostics struct {
	FFmpegAvailable  bool                  `json:"ffmpeg_available"`
	FFmpegVersion    string                `json:"ffmpeg_version,omitempty"`
	Session          VideoThumbnailSummary `json:"session"`
	Lifetime         VideoThumbnailSummary `json:"lifetime"`
	Persistent       bool                  `json:"persistent"`
	Pending          int                   `json:"pending"`
	Dropped          int64                 `json:"dropped"`
	PersistenceError string                `json:"persistence_error,omitempty"`
}

type ThumbnailTelemetry interface {
	RecordThumbnail(thumbnailmetrics.Attempt)
	ThumbnailSnapshot() thumbnailmetrics.Snapshot
}

type thumbnailTrace struct {
	atMS                                                                       int64
	started                                                                    time.Time
	container, codec, preferredProvider, finalProvider, status, fallbackReason string
	nativeDurationMS, ffmpegDurationMS                                         float64
	outputBytes                                                                int64
	nativeAttempted, nativeSucceeded, ffmpegAttempted, ffmpegSucceeded         bool
}

func (t thumbnailTrace) attempt() thumbnailmetrics.Attempt {
	duration := float64(0)
	if !t.started.IsZero() {
		duration = float64(time.Since(t.started)) / float64(time.Millisecond)
	}
	return thumbnailmetrics.Attempt{
		ID: rand.Text(), AtMS: t.atMS, Container: t.container, Codec: t.codec,
		PreferredProvider: t.preferredProvider, FinalProvider: t.finalProvider,
		Status: t.status, FallbackReason: t.fallbackReason,
		NativeDurationMS: t.nativeDurationMS, FFmpegDurationMS: t.ffmpegDurationMS,
		TotalDurationMS: duration, OutputBytes: t.outputBytes,
		NativeAttempted: t.nativeAttempted, NativeSucceeded: t.nativeSucceeded,
		FFmpegAttempted: t.ffmpegAttempted, FFmpegSucceeded: t.ffmpegSucceeded,
	}
}

type thumbnailDiagnostics struct {
	mu     sync.Mutex
	totals thumbnailmetrics.Totals
	recent []VideoThumbnailAttempt
}

func (d *thumbnailDiagnostics) record(trace thumbnailTrace) {
	if d == nil || (!trace.nativeAttempted && !trace.ffmpegAttempted) {
		return
	}
	a := trace.attempt()
	d.mu.Lock()
	defer d.mu.Unlock()
	d.totals.Add(a)
	d.recent = append(d.recent, a)
	if len(d.recent) > 32 {
		copy(d.recent, d.recent[len(d.recent)-32:])
		d.recent = d.recent[:32]
	}
}

func thumbnailSummary(t thumbnailmetrics.Totals, recent []thumbnailmetrics.Attempt) VideoThumbnailSummary {
	v := VideoThumbnailSummary{Attempts: t.Attempts, NativeAttempts: t.NativeAttempts, NativeSuccesses: t.NativeSuccesses,
		Fallbacks: t.Fallbacks, FFmpegAttempts: t.FFmpegAttempts, FFmpegSuccesses: t.FFmpegSuccesses,
		LastTotalDurationMS: t.LastTotalDurationMS, Failures: t.Failures, Cancellations: t.Cancellations,
		Recent: append([]thumbnailmetrics.Attempt{}, recent...), H264Attempts: t.H264Attempts, H265Attempts: t.H265Attempts, CodecStatsSinceMS: t.CodecStatsSinceMS}
	if t.NativeAttempts > 0 {
		v.NativeAverageDurationMS = t.NativeDurationMS / float64(t.NativeAttempts)
	}
	if t.FFmpegAttempts > 0 {
		v.FFmpegAverageDurationMS = t.FFmpegDurationMS / float64(t.FFmpegAttempts)
	}
	return v
}

func (d *thumbnailDiagnostics) snapshot(available bool, version string) VideoThumbnailDiagnostics {
	v := VideoThumbnailDiagnostics{FFmpegAvailable: available, FFmpegVersion: version}
	if d == nil {
		return v
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	v.Session = thumbnailSummary(d.totals, d.recent)
	return v
}

type thumbnailError struct {
	reason string
	err    error
}

func (e *thumbnailError) Error() string               { return e.reason + ": " + e.err.Error() }
func (e *thumbnailError) Unwrap() error               { return e.err }
func thumbnailFailure(reason string, err error) error { return &thumbnailError{reason, err} }

func thumbnailProviderName(provider videoThumbnailProvider) string {
	if provider == nil {
		return "none"
	}
	return provider.name()
}

func thumbnailContainer(path string) string {
	ext := strings.TrimPrefix(strings.ToLower(filepath.Ext(path)), ".")
	switch ext {
	case "mp4", "mov", "m4v", "webm", "flv", "mkv", "avi":
		return ext
	}
	return "unknown"
}

func thumbnailFallbackReason(err error) string {
	var classified *thumbnailError
	if errors.As(err, &classified) {
		return classified.reason
	}
	if errors.Is(err, errNativeThumbnailUnsupported) {
		return "native_unsupported"
	}
	if errors.Is(err, errThumbnailUnavailable) {
		return "provider_unavailable"
	}
	return "provider_error"
}

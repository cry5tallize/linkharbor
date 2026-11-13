package bridge

import "testing"

func TestThumbnailDiagnosticsRecordsFallback(t *testing.T) {
	diagnostics := &thumbnailDiagnostics{}
	diagnostics.record(thumbnailTrace{
		atMS:              100,
		container:         "mp4",
		preferredProvider: "pure_go",
		finalProvider:     "ffmpeg",
		status:            "ffmpeg_fallback_success",
		fallbackReason:    "native_unsupported",
		nativeDurationMS:  10,
		ffmpegDurationMS:  20,
		nativeAttempted:   true,
		ffmpegAttempted:   true,
		ffmpegSucceeded:   true,
	})

	got := diagnostics.snapshot(true, "ffmpeg version")
	if !got.FFmpegAvailable || got.FFmpegVersion != "ffmpeg version" || got.Session.NativeAttempts != 1 || got.Session.Fallbacks != 1 || got.Session.FFmpegSuccesses != 1 || got.Session.NativeAverageDurationMS != 10 || got.Session.FFmpegAverageDurationMS != 20 {
		t.Fatalf("diagnostics counters: %+v", got)
	}
	if len(got.Session.Recent) != 1 || got.Session.Recent[0].FallbackReason != "native_unsupported" {
		t.Fatalf("recent diagnostics: %+v", got.Session.Recent)
	}
}

func TestThumbnailDiagnosticsBoundsRecentResults(t *testing.T) {
	diagnostics := &thumbnailDiagnostics{}
	for i := 0; i < 40; i++ {
		diagnostics.record(thumbnailTrace{atMS: int64(i), nativeAttempted: true, status: "failed"})
	}
	got := diagnostics.snapshot(false, "")
	if len(got.Session.Recent) != 32 {
		t.Fatalf("recent length = %d, want 32", len(got.Session.Recent))
	}
	if got.Session.Recent[0].AtMS != 8 || got.Session.Recent[31].AtMS != 39 {
		t.Fatalf("recent bounds: first=%d last=%d", got.Session.Recent[0].AtMS, got.Session.Recent[31].AtMS)
	}
}

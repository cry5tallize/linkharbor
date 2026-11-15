package thumbnailmetrics

// Attempt contains only bounded, redacted diagnostics, never paths or decoder output.
type Attempt struct {
	ID                string  `json:"id"`
	AtMS              int64   `json:"at_ms"`
	Container         string  `json:"container"`
	Codec             string  `json:"codec,omitempty"`
	PreferredProvider string  `json:"preferred_provider"`
	FinalProvider     string  `json:"final_provider"`
	Status            string  `json:"status"`
	FallbackReason    string  `json:"fallback_reason,omitempty"`
	NativeDurationMS  float64 `json:"native_duration_ms"`
	FFmpegDurationMS  float64 `json:"ffmpeg_duration_ms"`
	TotalDurationMS   float64 `json:"total_duration_ms"`
	OutputBytes       int64   `json:"output_bytes"`
	NativeAttempted   bool    `json:"native_attempted"`
	NativeSucceeded   bool    `json:"native_succeeded"`
	FFmpegAttempted   bool    `json:"ffmpeg_attempted"`
	FFmpegSucceeded   bool    `json:"ffmpeg_succeeded"`
}

type Totals struct {
	NativeAttempts      int64   `json:"native_attempts"`
	NativeSuccesses     int64   `json:"native_successes"`
	NativeDurationMS    float64 `json:"native_duration_ms"`
	Fallbacks           int64   `json:"fallbacks"`
	FFmpegAttempts      int64   `json:"ffmpeg_attempts"`
	FFmpegSuccesses     int64   `json:"ffmpeg_successes"`
	FFmpegDurationMS    float64 `json:"ffmpeg_duration_ms"`
	Failures            int64   `json:"failures"`
	Cancellations       int64   `json:"cancellations"`
	LastTotalDurationMS float64 `json:"last_total_duration_ms"`
	LastAtMS            int64   `json:"last_at_ms"`
	Attempts            int64   `json:"attempts"`
	H264Attempts        int64   `json:"h264_attempts"`
	H265Attempts        int64   `json:"h265_attempts"`
	CodecStatsSinceMS   int64   `json:"codec_stats_since_ms"`
}

func (t *Totals) Add(a Attempt) {
	t.Attempts++
	if t.CodecStatsSinceMS == 0 {
		t.CodecStatsSinceMS = a.AtMS
	}
	switch a.Codec {
	case "h264":
		t.H264Attempts++
	case "hevc", "h265":
		t.H265Attempts++
	}
	if a.NativeAttempted {
		t.NativeAttempts++
		t.NativeDurationMS += a.NativeDurationMS
	}
	if a.NativeSucceeded {
		t.NativeSuccesses++
	}
	if a.FFmpegAttempted {
		t.FFmpegAttempts++
		t.FFmpegDurationMS += a.FFmpegDurationMS
		if a.NativeAttempted {
			t.Fallbacks++
		}
	}
	if a.FFmpegSucceeded {
		t.FFmpegSuccesses++
	}
	if a.Status == "failed" {
		t.Failures++
	}
	if a.Status == "canceled" || a.Status == "timed_out" {
		t.Cancellations++
	}
	if a.AtMS >= t.LastAtMS {
		t.LastAtMS = a.AtMS
		t.LastTotalDurationMS = a.TotalDurationMS
	}
}

type Snapshot struct {
	Session          Totals
	Lifetime         Totals
	Recent           []Attempt
	SessionRecent    []Attempt
	Pending          int
	Dropped          int64
	PersistenceError string
	Persistent       bool
}

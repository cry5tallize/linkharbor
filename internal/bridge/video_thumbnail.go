package bridge

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"image/jpeg"
	"io"
	"math"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// videoThumbnailProvider decodes one local video into a validated JPEG thumbnail.
// Providers are ordered: the first successful provider wins, while unsupported
// inputs may fall through to the next provider.
type videoThumbnailProvider interface {
	name() string
	frame(context.Context, string, os.FileInfo) ([]byte, error)
}

// Optional local tools only: never download a binary or send media to a service.
type videoThumbnailer struct {
	ffmpeg        string
	ffmpegVersion string
	ffprobe       string
	cacheDir      string
	providers     []videoThumbnailProvider
	diagnostics   *thumbnailDiagnostics
	telemetry     ThumbnailTelemetry
}

type ffmpegThumbnailProvider struct {
	owner *videoThumbnailer
}

func (p *ffmpegThumbnailProvider) name() string {
	return "ffmpeg"
}

func (p *ffmpegThumbnailProvider) frame(ctx context.Context, path string, info os.FileInfo) ([]byte, error) {
	return p.owner.ffmpegFrame(ctx, path, info)
}

func newVideoThumbnailer() *videoThumbnailer {
	executable, err := os.Executable()
	if err != nil {
		return nil
	}
	ffmpeg, _ := exec.LookPath("ffmpeg")
	ffprobe, _ := exec.LookPath("ffprobe")
	v := &videoThumbnailer{ffmpeg: ffmpeg, ffmpegVersion: readFFmpegVersion(ffmpeg), ffprobe: ffprobe, cacheDir: filepath.Join(filepath.Dir(executable), ".cache"), diagnostics: &thumbnailDiagnostics{}}
	v.providers = []videoThumbnailProvider{&nativeThumbnailProvider{}, &ffmpegThumbnailProvider{owner: v}}
	return v
}

// NewVideoThumbnailer creates the process-local provider chain used by media previews.
func NewVideoThumbnailer(telemetry ...ThumbnailTelemetry) *videoThumbnailer {
	v := newVideoThumbnailer()
	if v != nil && len(telemetry) > 0 {
		v.telemetry = telemetry[0]
	}
	return v
}

func (v *videoThumbnailer) Diagnostics() VideoThumbnailDiagnostics {
	if v == nil {
		return VideoThumbnailDiagnostics{}
	}
	if v.telemetry != nil {
		s := v.telemetry.ThumbnailSnapshot()
		return VideoThumbnailDiagnostics{FFmpegAvailable: v.ffmpeg != "", FFmpegVersion: v.ffmpegVersion,
			Session: thumbnailSummary(s.Session, s.SessionRecent), Lifetime: thumbnailSummary(s.Lifetime, s.Recent),
			Persistent: s.Persistent, Pending: s.Pending, Dropped: s.Dropped, PersistenceError: s.PersistenceError}
	}
	return v.diagnostics.snapshot(v.ffmpeg != "", v.ffmpegVersion)
}

func readFFmpegVersion(executable string) string {
	if executable == "" {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	stdout, _, err := thumbnailCommand(ctx, executable, 8<<10, "-version")
	if err != nil {
		return ""
	}
	version, _, _ := strings.Cut(string(stdout), "\n")
	return strings.TrimSpace(version)
}

func (v *videoThumbnailer) frame(parent context.Context, path string, info os.FileInfo) ([]byte, error) {
	ctx, cancel := context.WithTimeout(parent, 15*time.Second)
	defer cancel()
	started := time.Now()
	trace := thumbnailTrace{atMS: started.UnixMilli(), started: started, container: thumbnailContainer(path), preferredProvider: "pure_go"}
	defer func() {
		if v.telemetry != nil && (trace.nativeAttempted || trace.ffmpegAttempted) {
			v.telemetry.RecordThumbnail(trace.attempt())
		} else if v.diagnostics != nil {
			v.diagnostics.record(trace)
		}
	}()
	path, err := filepath.Abs(path)
	if err != nil {
		trace.status = "failed"
		trace.fallbackReason = "path_error"
		return nil, err
	}
	// Include a version for extraction settings. File replacement invalidates
	// the cover even when its name and size have not changed.
	key := sha256.Sum256([]byte(fmt.Sprintf("video-cover-v5\x00%s\x00%d\x00%d", path, info.Size(), info.ModTime().UnixNano())))
	name := fmt.Sprintf("video-%x.jpg", key)
	cachePath := filepath.Join(v.cacheDir, "video-covers", fmt.Sprintf("%02x", key[0]), name)
	if body, err := readVideoThumbnail(cachePath); err == nil {
		return body, nil
	}
	if body, err := readVideoThumbnail(filepath.Join(v.cacheDir, name)); err == nil {
		return body, nil
	}
	var lastErr error
	for _, provider := range v.providers {
		if err := ctx.Err(); err != nil {
			trace.status = "canceled"
			if errors.Is(err, context.DeadlineExceeded) {
				trace.status = "timed_out"
			}
			return nil, err
		}
		name := thumbnailProviderName(provider)
		started := time.Now()
		switch name {
		case "pure_go":
			trace.nativeAttempted = true
		case "ffmpeg":
			trace.ffmpegAttempted = true
		}
		var body []byte
		var err error
		if native, ok := provider.(interface {
			frameWithCodec(context.Context, string) ([]byte, string, error)
		}); ok {
			body, trace.codec, err = native.frameWithCodec(ctx, path)
		} else {
			body, err = provider.frame(ctx, path, info)
		}
		durationMS := float64(time.Since(started)) / float64(time.Millisecond)
		switch name {
		case "pure_go":
			trace.nativeDurationMS += durationMS
		case "ffmpeg":
			trace.ffmpegDurationMS += durationMS
		}
		if err == nil {
			if err = ctx.Err(); err != nil {
				trace.status = "canceled"
				if errors.Is(err, context.DeadlineExceeded) {
					trace.status = "timed_out"
				}
				return nil, err
			}
			if validationErr := validateVideoThumbnail(body); validationErr != nil {
				lastErr = validationErr
				trace.fallbackReason = "output_invalid"
				continue
			}
			if err := saveVideoThumbnail(cachePath, body); err != nil {
				trace.status = "failed"
				trace.fallbackReason = "cache_write"
				return nil, err
			}
			trace.finalProvider = name
			trace.outputBytes = int64(len(body))
			if name == "pure_go" {
				trace.nativeSucceeded = true
				trace.status = "native_success"
			} else if trace.nativeAttempted {
				trace.ffmpegSucceeded = true
				trace.status = "ffmpeg_fallback_success"
			} else {
				trace.ffmpegSucceeded = true
				trace.status = "ffmpeg_success"
			}
			return body, nil
		}
		lastErr = err
		if trace.fallbackReason == "" {
			trace.fallbackReason = thumbnailFallbackReason(err)
		}
		if ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			trace.status = "canceled"
			if errors.Is(ctx.Err(), context.DeadlineExceeded) || errors.Is(err, context.DeadlineExceeded) {
				trace.status = "timed_out"
			}
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, err
		}
	}
	trace.status = "failed"
	if lastErr != nil {
		return nil, lastErr
	}
	return nil, errThumbnailUnavailable
}

func (v *videoThumbnailer) ffmpegFrame(ctx context.Context, path string, _ os.FileInfo) ([]byte, error) {
	// Previously generated covers still work when FFmpeg is no longer on PATH.
	if v.ffmpeg == "" {
		return nil, errThumbnailUnavailable
	}
	duration, err := v.duration(ctx, path)
	if err != nil {
		return nil, err
	}
	// Stay away from title/end cards. The on-disk cover keeps this random
	// choice stable across restarts until the file changes or it is removed.
	seek := duration * (0.1 + 0.8*rand.Float64())
	for _, position := range []float64{seek, 0} {
		body, err := v.extract(ctx, path, position)
		if err == nil {
			return body, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
	}
	return nil, errThumbnailUnavailable
}

func validateVideoThumbnail(body []byte) error {
	if len(body) == 0 || len(body) > 2<<20 {
		return errThumbnailUnavailable
	}
	config, err := jpeg.DecodeConfig(bytes.NewReader(body))
	if err != nil || config.Width <= 0 || config.Height <= 0 || config.Width > 640 || config.Height > 640 {
		return errThumbnailUnavailable
	}
	if _, err := jpeg.Decode(bytes.NewReader(body)); err != nil {
		return err
	}
	return nil
}

func readVideoThumbnail(path string) ([]byte, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	body, err := io.ReadAll(io.LimitReader(file, (2<<20)+1))
	if err != nil {
		return nil, err
	}
	if err := validateVideoThumbnail(body); err != nil {
		return nil, err
	}
	return body, nil
}

func saveVideoThumbnail(path string, body []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(filepath.Dir(path), ".video-cover-*.tmp")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	_, writeErr := file.Write(body)
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(file.Name(), path)
}

func (v *videoThumbnailer) extract(ctx context.Context, path string, position float64) ([]byte, error) {
	// Use the display aspect ratio (including non-square pixels), then emit a
	// square-pixel JPEG. FFmpeg also applies the video's rotation metadata.
	filter := "scale=w='max(2,trunc(min(640,640*dar)/2)*2)':h='max(2,trunc(min(640,640/dar)/2)*2)',setsar=1"
	body, _, err := thumbnailCommand(ctx, v.ffmpeg, 2<<20,
		"-hide_banner", "-loglevel", "error", "-nostdin", "-threads", "1", "-filter_threads", "1",
		"-protocol_whitelist", "file,pipe", "-ss", strconv.FormatFloat(position, 'f', 6, 64), "-i", path,
		"-map", "0:v:0", "-frames:v", "1", "-an", "-sn", "-vf", filter,
		"-threads", "1", "-q:v", "3", "-f", "image2pipe", "-vcodec", "mjpeg", "pipe:1")
	if err != nil {
		return nil, err
	}
	if _, err := jpeg.DecodeConfig(bytes.NewReader(body)); err != nil {
		return nil, err
	}
	return body, nil
}

var videoDurationPattern = regexp.MustCompile(`Duration:\s*(\d+):(\d+):(\d+(?:\.\d+)?)`)

func (v *videoThumbnailer) duration(ctx context.Context, path string) (float64, error) {
	if v.ffprobe != "" {
		body, _, err := thumbnailCommand(ctx, v.ffprobe, 16<<10,
			"-v", "error", "-protocol_whitelist", "file,pipe", "-select_streams", "v:0",
			"-show_entries", "format=duration:stream=duration", "-of", "json", path)
		var probe struct {
			Streams []struct{ Duration string } `json:"streams"`
			Format  struct{ Duration string }   `json:"format"`
		}
		if err == nil && json.Unmarshal(body, &probe) == nil {
			// The container can be longer than its video track (e.g. long audio).
			for _, stream := range probe.Streams {
				if duration := positiveDuration(stream.Duration); duration > 0 {
					return duration, nil
				}
			}
			if duration := positiveDuration(probe.Format.Duration); duration > 0 {
				return duration, nil
			}
		}
	}
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	// FFprobe is optional too. FFmpeg prints metadata before reporting the
	// expected "no output file" error; only its parsed duration is used here.
	_, metadata, _ := thumbnailCommand(ctx, v.ffmpeg, 1024,
		"-hide_banner", "-nostdin", "-protocol_whitelist", "file,pipe", "-i", path)
	parts := videoDurationPattern.FindSubmatch(metadata)
	if len(parts) == 4 {
		hours, _ := strconv.ParseFloat(string(parts[1]), 64)
		minutes, _ := strconv.ParseFloat(string(parts[2]), 64)
		seconds, _ := strconv.ParseFloat(string(parts[3]), 64)
		if duration := hours*3600 + minutes*60 + seconds; duration > 0 && !math.IsInf(duration, 0) {
			return duration, nil
		}
	}
	return 0, errThumbnailUnavailable
}

func positiveDuration(value string) float64 {
	duration, err := strconv.ParseFloat(value, 64)
	if err != nil || duration <= 0 || math.IsNaN(duration) || math.IsInf(duration, 0) {
		return 0
	}
	return duration
}

// Bound child-process output as well as run time, including malformed files.
type thumbnailOutput struct {
	buffer bytes.Buffer
	limit  int
}

func (b *thumbnailOutput) Write(p []byte) (int, error) {
	if len(p) > b.limit-b.buffer.Len() {
		return 0, fmt.Errorf("thumbnail process output exceeds limit")
	}
	return b.buffer.Write(p)
}

func (b *thumbnailOutput) Bytes() []byte {
	return b.buffer.Bytes()
}

func thumbnailCommand(ctx context.Context, executable string, limit int, args ...string) ([]byte, []byte, error) {
	cmd := exec.CommandContext(ctx, executable, args...)
	hideThumbnailWindow(cmd)
	cmd.WaitDelay = time.Second
	stdout := &thumbnailOutput{limit: limit}
	stderr := &thumbnailOutput{limit: 32 << 10}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err := cmd.Run()
	return stdout.Bytes(), stderr.Bytes(), err
}

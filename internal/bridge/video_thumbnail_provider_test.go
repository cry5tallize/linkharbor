package bridge

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"os"
	"path/filepath"
	"testing"
)

type thumbnailProviderFunc func(context.Context, string, os.FileInfo) ([]byte, error)

type namedThumbnailProvider struct {
	label string
	call  thumbnailProviderFunc
}

func (p namedThumbnailProvider) name() string { return p.label }
func (p namedThumbnailProvider) frame(ctx context.Context, path string, info os.FileInfo) ([]byte, error) {
	return p.call(ctx, path, info)
}

func TestThumbnailCacheWriteFailureDoesNotCountAsProviderSuccess(t *testing.T) {
	source := filepathForThumbnailTest(t)
	info, _ := os.Stat(source)
	cacheFile := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(cacheFile, []byte("occupied"), 0600); err != nil {
		t.Fatal(err)
	}
	v := &videoThumbnailer{cacheDir: cacheFile, diagnostics: &thumbnailDiagnostics{}, providers: []videoThumbnailProvider{
		namedThumbnailProvider{"pure_go", func(context.Context, string, os.FileInfo) ([]byte, error) { return testThumbnailJPEG(t), nil }},
	}}
	if _, err := v.frame(context.Background(), source, info); err == nil {
		t.Fatal("expected cache write failure")
	}
	stats := v.Diagnostics().Session
	if stats.Failures != 1 || stats.NativeSuccesses != 0 || stats.Recent[0].FallbackReason != "cache_write" || stats.Recent[0].FinalProvider != "" {
		t.Fatalf("inconsistent result: %+v", stats)
	}
}

func TestThumbnailFallbackAndProviderDeadlineAccounting(t *testing.T) {
	source := filepathForThumbnailTest(t)
	info, _ := os.Stat(source)
	for _, timeout := range []bool{false, true} {
		fallbackCalls := 0
		v := &videoThumbnailer{cacheDir: t.TempDir(), diagnostics: &thumbnailDiagnostics{}, providers: []videoThumbnailProvider{
			namedThumbnailProvider{"pure_go", func(context.Context, string, os.FileInfo) ([]byte, error) {
				if timeout {
					return nil, context.DeadlineExceeded
				}
				return nil, thumbnailFailure("format_unsupported", errNativeThumbnailUnsupported)
			}},
			namedThumbnailProvider{"ffmpeg", func(context.Context, string, os.FileInfo) ([]byte, error) {
				fallbackCalls++
				return testThumbnailJPEG(t), nil
			}},
		}}
		_, err := v.frame(context.Background(), source, info)
		s := v.Diagnostics().Session
		if timeout {
			if !errors.Is(err, context.DeadlineExceeded) || fallbackCalls != 0 || s.Cancellations != 1 || s.Failures != 0 {
				t.Fatalf("timeout started fallback: %+v %v", s, err)
			}
		} else if err != nil || fallbackCalls != 1 || s.Fallbacks != 1 || s.FFmpegSuccesses != 1 || s.Recent[0].Status != "ffmpeg_fallback_success" {
			t.Fatalf("fallback result: %+v %v", s, err)
		}
	}
}

func (f thumbnailProviderFunc) name() string {
	return "test"
}

func (f thumbnailProviderFunc) frame(ctx context.Context, path string, info os.FileInfo) ([]byte, error) {
	return f(ctx, path, info)
}

func TestVideoThumbnailerFallsThroughProviders(t *testing.T) {
	source := filepath.Join(t.TempDir(), "video.mp4")
	if err := os.WriteFile(source, []byte("video"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	body := testThumbnailJPEG(t)
	firstCalls, secondCalls := 0, 0
	thumbnailer := &videoThumbnailer{
		cacheDir: t.TempDir(),
		providers: []videoThumbnailProvider{
			thumbnailProviderFunc(func(context.Context, string, os.FileInfo) ([]byte, error) {
				firstCalls++
				return nil, errThumbnailUnavailable
			}),
			thumbnailProviderFunc(func(context.Context, string, os.FileInfo) ([]byte, error) {
				secondCalls++
				return body, nil
			}),
		},
	}

	got, err := thumbnailer.frame(context.Background(), source, info)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, body) {
		t.Fatal("provider result was changed")
	}
	if firstCalls != 1 || secondCalls != 1 {
		t.Fatalf("provider calls: first=%d second=%d", firstCalls, secondCalls)
	}

	got, err = thumbnailer.frame(context.Background(), source, info)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, body) {
		t.Fatal("cached result was changed")
	}
	if firstCalls != 1 || secondCalls != 1 {
		t.Fatalf("cache miss after success: first=%d second=%d", firstCalls, secondCalls)
	}
}

func TestVideoThumbnailerStopsAfterCancellation(t *testing.T) {
	source := filepath.Join(t.TempDir(), "video.mp4")
	if err := os.WriteFile(source, []byte("video"), 0600); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	secondCalled := false
	thumbnailer := &videoThumbnailer{
		cacheDir: t.TempDir(),
		providers: []videoThumbnailProvider{
			thumbnailProviderFunc(func(context.Context, string, os.FileInfo) ([]byte, error) {
				return nil, errors.New("provider canceled")
			}),
			thumbnailProviderFunc(func(context.Context, string, os.FileInfo) ([]byte, error) {
				secondCalled = true
				return nil, nil
			}),
		},
	}

	_, err = thumbnailer.frame(ctx, source, info)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("error = %v, want context canceled", err)
	}
	if secondCalled {
		t.Fatal("provider chain continued after cancellation")
	}
}

func testThumbnailJPEG(t *testing.T) []byte {
	t.Helper()
	var body bytes.Buffer
	picture := image.NewRGBA(image.Rect(0, 0, 2, 2))
	picture.Set(0, 0, color.RGBA{R: 255, A: 255})
	if err := jpeg.Encode(&body, picture, &jpeg.Options{Quality: 80}); err != nil {
		t.Fatal(err)
	}
	return body.Bytes()
}

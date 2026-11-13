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

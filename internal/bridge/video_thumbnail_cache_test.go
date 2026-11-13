package bridge

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestThumbnailCacheSuppressesRepeatedVideoFailure(t *testing.T) {
	source := filepathForThumbnailTest(t)
	info, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	video := &videoThumbnailer{
		cacheDir: t.TempDir(),
		providers: []videoThumbnailProvider{thumbnailProviderFunc(func(context.Context, string, os.FileInfo) ([]byte, error) {
			calls++
			return nil, errThumbnailUnavailable
		})},
		diagnostics: &thumbnailDiagnostics{},
	}
	cache := &thumbnailCache{files: make(map[string]thumbnailEntry), gate: make(chan struct{}, 1), video: video}
	file, err := os.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	if _, err = cache.get(context.Background(), "failure", file, info, true); !errors.Is(err, errThumbnailUnavailable) {
		t.Fatalf("first error = %v", err)
	}
	if _, err = cache.get(context.Background(), "failure", file, info, true); !errors.Is(err, errThumbnailUnavailable) {
		t.Fatalf("cached error = %v", err)
	}
	if calls != 1 {
		t.Fatalf("provider calls = %d, want 1", calls)
	}
}

func TestThumbnailCacheDoesNotCacheCanceledVideoFailure(t *testing.T) {
	source := filepathForThumbnailTest(t)
	info, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	ctx, cancel := context.WithCancel(context.Background())
	video := &videoThumbnailer{
		cacheDir: t.TempDir(),
		providers: []videoThumbnailProvider{thumbnailProviderFunc(func(context.Context, string, os.FileInfo) ([]byte, error) {
			calls++
			cancel()
			return nil, context.Canceled
		})},
		diagnostics: &thumbnailDiagnostics{},
	}
	cache := &thumbnailCache{files: make(map[string]thumbnailEntry), gate: make(chan struct{}, 1), video: video}
	file, err := os.Open(source)
	if err != nil {
		t.Fatal(err)
	}
	defer file.Close()

	if _, err = cache.get(ctx, "canceled", file, info, true); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled error = %v", err)
	}
	if _, err = cache.get(context.Background(), "canceled", file, info, true); !errors.Is(err, context.Canceled) {
		t.Fatalf("second canceled error = %v", err)
	}
	if calls != 2 {
		t.Fatalf("provider calls = %d, want 2", calls)
	}
}

func filepathForThumbnailTest(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "video.mp4")
	if err := os.WriteFile(path, []byte("video"), 0600); err != nil {
		t.Fatal(err)
	}
	return path
}

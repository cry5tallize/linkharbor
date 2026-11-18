package bridge

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestVideoThumbnailReadsLegacyAndWritesShardedCache(t *testing.T) {
	source := filepathForThumbnailTest(t)
	info, err := os.Stat(source)
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("video-cover-v5\x00%s\x00%d\x00%d", source, info.Size(), info.ModTime().UnixNano()))))
	name := "video-" + key + ".jpg"
	old := filepath.Join(root, name)
	want := testThumbnailJPEG(t)
	if err = os.WriteFile(old, want, 0600); err != nil {
		t.Fatal(err)
	}
	calls := 0
	v := &videoThumbnailer{cacheDir: root, providers: []videoThumbnailProvider{thumbnailProviderFunc(func(context.Context, string, os.FileInfo) ([]byte, error) {
		calls++
		return want, nil
	})}}
	if got, err := v.frame(context.Background(), source, info); err != nil || !bytes.Equal(got, want) || calls != 0 {
		t.Fatalf("legacy cache was not used: calls=%d, %v", calls, err)
	}
	if _, err = os.Stat(old); err != nil {
		t.Fatalf("legacy file was moved: %v", err)
	}
	if err = os.Remove(old); err != nil {
		t.Fatal(err)
	}
	if _, err = v.frame(context.Background(), source, info); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(filepath.Join(root, "video-covers", key[:2], name))
	if err != nil || !bytes.Equal(got, want) || calls != 1 {
		t.Fatalf("new cache missing from shard: calls=%d, %v", calls, err)
	}
}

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

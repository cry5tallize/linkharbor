package bridge

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"os"
	"sync"
	"time"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

type thumbnailCache struct {
	mu    sync.Mutex
	files map[string]thumbnailEntry
	gate  chan struct{}
	video *videoThumbnailer
}

type thumbnailEntry struct {
	body    []byte
	retryAt time.Time
}

var errThumbnailUnavailable = errors.New("thumbnail unavailable")

func (c *thumbnailCache) cached(key string) ([]byte, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, found := c.files[key]
	if found && entry.body == nil && !time.Now().Before(entry.retryAt) {
		delete(c.files, key)
		return nil, false
	}
	return entry.body, found
}

func (c *thumbnailCache) get(ctx context.Context, id string, file *os.File, info os.FileInfo, video bool) ([]byte, error) {
	if video && c.video == nil {
		return nil, errThumbnailUnavailable
	}
	key := fmt.Sprintf("%t:%s:%d:%d", video, id, info.Size(), info.ModTime().UnixNano())
	cached, found := c.cached(key)
	if found {
		if cached == nil {
			return nil, errThumbnailUnavailable
		}
		return cached, nil
	}
	select {
	case c.gate <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-c.gate }()
	cached, found = c.cached(key)
	if found {
		if cached == nil {
			return nil, errThumbnailUnavailable
		}
		return cached, nil
	}
	var body []byte
	var err error
	if video {
		body, err = c.video.frame(ctx, file.Name(), info)
	} else {
		body, err = imageThumbnail(file)
	}
	// A canceled webview request must not poison later requests. Other video
	// failures are remembered to avoid repeatedly spawning an external process.
	if err != nil && (!video || ctx.Err() != nil || errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded)) {
		return nil, err
	}
	c.mu.Lock()
	if len(c.files) >= 128 {
		c.files = make(map[string]thumbnailEntry)
	}
	c.files[key] = thumbnailEntry{body: body, retryAt: time.Now().Add(time.Minute)}
	c.mu.Unlock()
	return body, err
}

func imageThumbnail(file *os.File) ([]byte, error) {
	config, _, err := image.DecodeConfig(file)
	if err != nil {
		return nil, err
	}
	if config.Width <= 0 || config.Height <= 0 || int64(config.Width)*int64(config.Height) > 25_000_000 {
		return nil, fmt.Errorf("image too large")
	}
	if _, err = file.Seek(0, 0); err != nil {
		return nil, err
	}
	source, _, err := image.Decode(file)
	if err != nil {
		return nil, err
	}
	width, height := config.Width, config.Height
	if width > 200 || height > 200 {
		if width >= height {
			height = max(1, height*200/width)
			width = 200
		} else {
			width = max(1, width*200/height)
			height = 200
		}
	}
	resized := image.NewRGBA(image.Rect(0, 0, width, height))
	draw.ApproxBiLinear.Scale(resized, resized.Bounds(), source, source.Bounds(), draw.Src, nil)
	var body bytes.Buffer
	if err = jpeg.Encode(&body, resized, &jpeg.Options{Quality: 80}); err != nil {
		return nil, err
	}
	return body.Bytes(), nil
}

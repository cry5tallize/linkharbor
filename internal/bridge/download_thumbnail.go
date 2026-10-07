package bridge

import (
	"bytes"
	"context"
	"fmt"
	"image"
	_ "image/gif"
	"image/jpeg"
	_ "image/png"
	"os"
	"sync"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
)

type thumbnailCache struct {
	mu    sync.Mutex
	files map[string][]byte
	gate  chan struct{}
}

func (c *thumbnailCache) get(ctx context.Context, id string, file *os.File, info os.FileInfo) ([]byte, error) {
	key := fmt.Sprintf("%s:%d:%d", id, info.Size(), info.ModTime().UnixNano())
	c.mu.Lock()
	cached := c.files[key]
	c.mu.Unlock()
	if cached != nil {
		return cached, nil
	}
	select {
	case c.gate <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-c.gate }()
	c.mu.Lock()
	cached = c.files[key]
	c.mu.Unlock()
	if cached != nil {
		return cached, nil
	}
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
	c.mu.Lock()
	if len(c.files) >= 128 {
		c.files = make(map[string][]byte)
	}
	c.files[key] = body.Bytes()
	c.mu.Unlock()
	return body.Bytes(), nil
}

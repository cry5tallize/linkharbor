package bridge

import (
	"bytes"
	"context"
	"errors"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/cry5tallize/linkharbor/internal/modules/downloads"
)

// Media is addressed by persisted IDs, never a path supplied by the webview.
func DownloadMediaHandler(backend DownloadBackend, assets http.Handler, thumbnailers ...*videoThumbnailer) http.Handler {
	var video *videoThumbnailer
	if len(thumbnailers) > 0 {
		video = thumbnailers[0]
	} else {
		video = newVideoThumbnailer()
	}
	cache := &thumbnailCache{files: make(map[string]thumbnailEntry), gate: make(chan struct{}, 1), video: video}
	coverSource, hasCoverSource := backend.(interface {
		OpenVideoCover(context.Context, string, string) (*os.File, error)
	})
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/download-media/") {
			assets.ServeHTTP(w, r)
			return
		}
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
			return
		}
		parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/download-media/"), "/")
		if len(parts) != 2 || len(parts[0]) == 0 || len(parts[1]) == 0 || len(parts[0]) > 128 || len(parts[1]) > 128 {
			http.NotFound(w, r)
			return
		}
		var file *os.File
		var item downloads.Item
		var task downloads.Task
		thumb := r.URL.Query().Get("thumb") == "1"
		err := backend.WithDownloads(r.Context(), func(ctx context.Context, d *downloads.Service) error {
			var err error
			item, err = d.File(ctx, parts[0], parts[1])
			if err != nil {
				return err
			}
			if thumb && item.Kind == downloads.MediaVideo && hasCoverSource {
				task, _ = d.GetTask(ctx, item.TaskID)
			}
			file, err = openResult(item.Result)
			return err
		})
		if err != nil {
			http.Error(w, "file unavailable", http.StatusNotFound)
			return
		}
		defer file.Close()
		info, err := file.Stat()
		if err != nil || !info.Mode().IsRegular() {
			http.NotFound(w, r)
			return
		}
		if task.NoteID != "" && task.SnapshotID != "" {
			cover, err := coverSource.OpenVideoCover(r.Context(), task.NoteID, task.SnapshotID)
			if err == nil {
				defer cover.Close()
				if coverInfo, statErr := cover.Stat(); statErr == nil {
					w.Header().Set("Content-Type", "image/webp")
					w.Header().Set("X-Content-Type-Options", "nosniff")
					w.Header().Set("Cache-Control", "private, no-cache")
					http.ServeContent(w, r, "cover.webp", coverInfo.ModTime(), cover)
					return
				}
			}
			if r.Context().Err() != nil {
				return
			}
		}
		contentType := mime.TypeByExtension(filepath.Ext(item.Result.RelativePath))
		if contentType == "" || contentType == "application/octet-stream" {
			var header [512]byte
			n, _ := file.Read(header[:])
			contentType = http.DetectContentType(header[:n])
			if _, err = file.Seek(0, 0); err != nil {
				http.NotFound(w, r)
				return
			}
		}
		if thumb && (item.Kind == downloads.MediaImage || item.Kind == downloads.MediaVideo || item.Kind == downloads.MediaMotion) {
			body, err := cache.get(r.Context(), item.ID, file, info, item.Kind != downloads.MediaImage)
			if err == nil {
				w.Header().Set("Content-Type", "image/jpeg")
				w.Header().Set("X-Content-Type-Options", "nosniff")
				w.Header().Set("Cache-Control", "private, no-cache")
				http.ServeContent(w, r, "thumbnail.jpg", info.ModTime(), bytes.NewReader(body))
				return
			}
			http.Error(w, "thumbnail unavailable", http.StatusNotFound)
			return
		}
		if item.Kind == downloads.MediaText || item.Kind >= downloads.MediaPretty {
			contentType = "text/plain; charset=utf-8"
		}
		if !strings.HasPrefix(contentType, "image/") && !strings.HasPrefix(contentType, "video/") && !strings.HasPrefix(contentType, "text/plain") {
			contentType = "application/octet-stream"
		}
		if strings.HasPrefix(contentType, "image/svg") {
			contentType = "application/octet-stream"
		}
		if contentType != "" {
			w.Header().Set("Content-Type", contentType)
		}
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Cache-Control", "private, no-cache")
		http.ServeContent(w, r, filepath.Base(item.Result.RelativePath), info.ModTime(), file)
	})
}
func openResult(result downloads.Result) (*os.File, error) {
	root, err := os.OpenRoot(result.Root)
	if err != nil {
		return nil, err
	}
	defer root.Close()
	file, err := root.Open(result.RelativePath)
	if err != nil {
		return nil, err
	}
	info, err := file.Stat()
	if err != nil || !info.Mode().IsRegular() {
		file.Close()
		return nil, errors.New("文件不存在或不可访问")
	}
	return file, nil
}

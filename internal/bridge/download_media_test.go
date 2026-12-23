package bridge_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"github.com/cry5tallize/linkharbor/internal/app"
	"github.com/cry5tallize/linkharbor/internal/bridge"
	"github.com/cry5tallize/linkharbor/internal/content"
	"github.com/cry5tallize/linkharbor/internal/modules/downloads"
	"github.com/cry5tallize/linkharbor/internal/modules/notes"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
	xhssdk "github.com/cry5tallize/linkharbor/internal/platform/xhs"
	"github.com/cry5tallize/linkharbor/internal/system/paths"
	_ "golang.org/x/image/webp"
)

func TestSavedVideoThumbnailUsesPlatformCoverOffline(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	var poster bytes.Buffer
	if err := jpeg.Encode(&poster, image.NewRGBA(image.Rect(0, 0, 40, 30)), nil); err != nil {
		t.Fatal(err)
	}
	var coverRequests atomic.Int32
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/cover.jpg" {
			coverRequests.Add(1)
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write(poster.Bytes())
			return
		}
		// Deliberately not playable: a thumbnail can only come from the cover.
		w.Header().Set("Content-Type", "video/mp4")
		_, _ = w.Write([]byte("\x00\x00\x00\x18ftypisom\x00\x00\x00\x00isommp42"))
	}))
	defer origin.Close()
	root := t.TempDir()
	rt, err := app.NewRuntime(paths.Development, root)
	if err != nil {
		t.Fatal(err)
	}
	if err = rt.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rt.Close() }()
	payload := notes.Payload{Platform: site.XHS, Note: content.Note{
		ID: "bbbbbbbbbbbbbbbbbbbbbbbb", Type: "video", Title: "platform poster",
		Video: &content.NoteVideoInfo{
			CoverVariants: []content.ImageVariant{{URL: origin.URL + "/cover.jpg", Format: "jpg"}},
			Streams:       []content.VideoStream{{StreamMetadata: content.StreamMetadata{Format: "mp4"}, URL: origin.URL + "/video.mp4"}},
		},
	}}
	importNote := func(p notes.Payload) notes.Detail {
		t.Helper()
		var detail notes.Detail
		if err := rt.WithNotes(ctx, func(ctx context.Context, service *notes.Service) error {
			var err error
			detail, err = service.ImportPayload(ctx, p)
			return err
		}); err != nil {
			t.Fatal(err)
		}
		return detail
	}
	oldPayload := payload
	oldVideo := *payload.Note.Video
	oldVideo.CoverVariants = nil
	oldPayload.Note.Video = &oldVideo
	oldDetail := importNote(oldPayload)
	oldURL := downloadVideoThumbnail(t, ctx, rt, oldDetail.Snapshot.ID)
	detail := importNote(payload)
	url := downloadVideoThumbnail(t, ctx, rt, detail.Snapshot.ID)
	serve := func(url string) {
		t.Helper()
		res := httptest.NewRecorder()
		thumbnailer := bridge.NewVideoThumbnailer(rt)
		bridge.DownloadMediaHandler(rt, http.NotFoundHandler(), thumbnailer).ServeHTTP(res, httptest.NewRequest("GET", url, nil).WithContext(ctx))
		cfg, _, err := image.DecodeConfig(bytes.NewReader(res.Body.Bytes()))
		if res.Code != http.StatusOK || res.Header().Get("Content-Type") != "image/webp" || err != nil || cfg.Width != 40 || cfg.Height != 30 {
			t.Fatalf("platform thumbnail: HTTP %d, type %q, size %dx%d, %v", res.Code, res.Header().Get("Content-Type"), cfg.Width, cfg.Height, err)
		}
		if stats := thumbnailer.Diagnostics().Session; stats.NativeAttempts != 0 || stats.FFmpegAttempts != 0 {
			t.Fatalf("platform cover should bypass both extractors: %+v", stats)
		}
	}
	serve(url)
	serve(oldURL)
	key := fmt.Sprintf("%x", sha256.Sum256([]byte("1\x00"+payload.Note.ID)))
	cacheRoot := filepath.Join(root, "cache", "note-covers")
	coverPath := filepath.Join(cacheRoot, key[:2], key+".webp")
	if _, err = os.Stat(coverPath); err != nil {
		t.Fatalf("cover not written to its shard: %v", err)
	}
	origin.Close()
	if err = rt.Close(); err != nil {
		t.Fatal(err)
	}
	rt, err = app.NewRuntime(paths.Development, root)
	if err != nil {
		t.Fatal(err)
	}
	if err = rt.Start(ctx); err != nil {
		t.Fatal(err)
	}
	serve(url)
	// Reparse the same work while offline. The cached image can be attached to
	// the new snapshot, and still serves the older download's identical poster.
	newDetail := importNote(payload)
	if cover, err := rt.OpenVideoCover(ctx, newDetail.Note.ID, newDetail.Snapshot.ID); err != nil {
		t.Fatalf("new snapshot did not reuse existing cover: %v", err)
	} else {
		cover.Close()
	}
	serve(url)
	legacy := filepath.Join(cacheRoot, fmt.Sprintf("%x.webp", sha256.Sum256([]byte(payload.Note.ID))))
	if err = os.Rename(coverPath, legacy); err != nil {
		t.Fatal(err)
	}
	serve(url)
	if _, err = os.Stat(legacy); err != nil {
		t.Fatalf("legacy cover should not be moved: %v", err)
	}
	if err = rt.ClearNoteCovers(ctx, []string{payload.Note.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(legacy); !os.IsNotExist(err) {
		t.Fatalf("legacy cover was not cleared: %v", err)
	}
	if n := coverRequests.Load(); n != 1 {
		t.Fatalf("cover requests = %d, want 1", n)
	}
}

func TestSavedVideoThumbnailExtractsWhenPlatformCoverIsUnavailable(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	video, err := os.ReadFile(filepath.Join("testdata", "thumbnail-h264.mp4"))
	if err != nil {
		t.Fatal(err)
	}
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/video.mp4":
			w.Header().Set("Content-Type", "video/mp4")
			_, _ = w.Write(video)
		case "/expired.jpg":
			w.WriteHeader(http.StatusForbidden)
		default:
			w.Header().Set("Content-Type", "image/jpeg")
			_, _ = w.Write([]byte("corrupt cover"))
		}
	}))
	defer origin.Close()
	rt, err := app.NewRuntime(paths.Development, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = rt.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	handler := bridge.DownloadMediaHandler(rt, http.NotFoundHandler())
	for name, cover := range map[string]string{"missing": "", "expired": "/expired.jpg", "corrupt": "/corrupt.jpg"} {
		t.Run(name, func(t *testing.T) {
			v := &content.NoteVideoInfo{Streams: []content.VideoStream{{StreamMetadata: content.StreamMetadata{Format: "mp4"}, URL: origin.URL + "/video.mp4"}}}
			if cover != "" {
				v.CoverVariants = []content.ImageVariant{{URL: origin.URL + cover}}
			}
			var d notes.Detail
			if err := rt.WithNotes(ctx, func(ctx context.Context, s *notes.Service) error {
				var err error
				d, err = s.ImportPayload(ctx, notes.Payload{Note: content.Note{ID: "cccccccccccccccccccccccc", Type: "video", Title: "fallback " + name, Video: v}})
				return err
			}); err != nil {
				t.Fatal(err)
			}
			url := downloadVideoThumbnail(t, ctx, rt, d.Snapshot.ID)
			res := httptest.NewRecorder()
			handler.ServeHTTP(res, httptest.NewRequest("GET", url, nil).WithContext(ctx))
			cfg, err := jpeg.DecodeConfig(bytes.NewReader(res.Body.Bytes()))
			if res.Code != http.StatusOK || err != nil || cfg.Width != 160 || cfg.Height != 96 {
				t.Fatalf("fallback: HTTP %d, size %dx%d, %v", res.Code, cfg.Width, cfg.Height, err)
			}
		})
	}
}

func downloadVideoThumbnail(t *testing.T, ctx context.Context, rt *app.Runtime, snapshot string) string {
	t.Helper()
	service := bridge.NewDownloadService(rt, nil)
	cfg := downloads.Defaults(t.TempDir())
	cfg.Media.VideoCover = false
	task, err := service.CreateTask(ctx, downloads.CreateTask{RequestID: "platform-poster-" + snapshot, SnapshotID: snapshot, Config: cfg})
	if err != nil {
		t.Fatal(err)
	}
	for task.State != downloads.Succeeded && ctx.Err() == nil {
		if task.State == downloads.Failed {
			t.Fatalf("video download failed: %+v", task.Failure)
		}
		time.Sleep(10 * time.Millisecond)
		task, err = service.GetTask(ctx, task.ID)
		if err != nil {
			t.Fatal(err)
		}
	}
	preview, err := service.GetPreview(ctx, task.ID)
	if err != nil || preview.Images != 0 || preview.Videos != 1 || len(preview.Files) != 1 {
		t.Fatalf("unexpected download preview: %+v, %v", preview, err)
	}
	return "/download-media/" + task.ID + "/" + preview.Files[0].ID + "?thumb=1"
}

func TestSavedMediaPreviewRangeThumbnailAndMissingFile(t *testing.T) {
	ctx := context.Background()
	var encoded bytes.Buffer
	picture := image.NewRGBA(image.Rect(0, 0, 400, 300))
	for y := 0; y < 300; y++ {
		for x := 0; x < 400; x++ {
			picture.Set(x, y, color.RGBA{uint8(x), uint8(y), 90, 255})
		}
	}
	if err := jpeg.Encode(&encoded, picture, nil); err != nil {
		t.Fatal(err)
	}
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		w.Write(encoded.Bytes())
	}))
	defer origin.Close()
	runtime, err := app.NewRuntime(paths.Development, t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err = runtime.Start(ctx); err != nil {
		t.Fatal(err)
	}
	defer runtime.Close()
	var detail notes.Detail
	err = runtime.WithNotes(ctx, func(ctx context.Context, s *notes.Service) error {
		var err error
		detail, err = s.ImportPayload(ctx, notes.Payload{Raw: []byte(`{}`), Note: xhssdk.Note{ID: "aaaaaaaaaaaaaaaaaaaaaaaa", Title: "local preview", User: xhssdk.NoteUser{ID: "author", Nickname: "preview author"}, Images: []xhssdk.NoteImageInfo{{Index: 0, Variants: []xhssdk.ImageVariant{{URL: origin.URL + "/picture.jpg", Format: "jpg", Scene: "WebDft"}}}}}})
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	service := bridge.NewDownloadService(runtime, nil)
	config := downloads.Defaults(t.TempDir())
	task, err := service.CreateTask(ctx, downloads.CreateTask{RequestID: "preview", SnapshotID: detail.Snapshot.ID, Config: config})
	if err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for task.State != downloads.Succeeded && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
		task, err = service.GetTask(ctx, task.ID)
		if err != nil {
			t.Fatal(err)
		}
	}
	if task.State != downloads.Succeeded {
		t.Fatalf("task: %+v", task)
	}
	preview, err := service.GetPreview(ctx, task.ID)
	if err != nil || preview.Images != 1 || len(preview.Files) != 1 || preview.ActiveMillis == nil {
		t.Fatalf("preview: %+v, %v", preview, err)
	}
	history, err := service.QueryHistory(ctx, downloads.ListInput{Search: "preview author", Limit: 50})
	if err != nil || len(history.Items) != 1 || history.Items[0].Preview.Images != 1 {
		t.Fatalf("history: %+v, %v", history, err)
	}
	empty, err := service.QueryHistory(ctx, downloads.ListInput{Search: "absent", Limit: 50})
	if err != nil || len(empty.Items) != 0 {
		t.Fatalf("search: %+v, %v", empty, err)
	}
	handler := bridge.DownloadMediaHandler(runtime, http.NotFoundHandler())
	path := "/download-media/" + task.ID + "/" + preview.Files[0].ID
	request := httptest.NewRequest("GET", path, nil)
	request.Header.Set("Range", "bytes=0-9")
	response := httptest.NewRecorder()
	handler.ServeHTTP(response, request)
	if response.Code != http.StatusPartialContent || !bytes.Equal(response.Body.Bytes(), encoded.Bytes()[:10]) {
		t.Fatalf("range: %d, %s", response.Code, response.Body.String())
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest("GET", path+"?thumb=1", nil))
	resized, _, err := image.Decode(bytes.NewReader(response.Body.Bytes()))
	if err != nil || resized.Bounds().Dx() != 200 || resized.Bounds().Dy() != 150 {
		t.Fatalf("thumbnail: %v, %d", err, response.Code)
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest("GET", "/download-media/other/"+preview.Files[0].ID, nil))
	if response.Code != http.StatusNotFound {
		t.Fatal("cross-task file was served")
	}
	options, err := service.GetCandidateOptions(ctx, detail.Snapshot.ID)
	if err != nil || len(options.Candidates) != 1 || options.Candidates[0].PreviewURL != origin.URL+"/picture.jpg" {
		t.Fatal(options, err)
	}
	summary, err := service.ListItemSummaries(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	items, err := service.ListTaskItems(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(summary) != len(items) || len(items) == 0 {
		t.Fatal("missing file summaries")
	}
	for i, row := range summary {
		item := items[i]
		if row.ID != item.ID || row.State != item.State || row.Kind != item.Kind || row.AssetKey != item.AssetKey ||
			row.Result.RelativePath != item.Result.RelativePath || row.Result.Bytes != item.Result.Bytes ||
			row.RelativePath != item.RelativePath || row.Representation.Format != item.Representation.Format {
			t.Fatalf("file summary mismatch: %+v", row)
		}
	}
	full, err := json.Marshal(items)
	if err != nil {
		t.Fatal(err)
	}
	compact, err := json.Marshal(summary)
	if err != nil || len(compact) >= len(full) || bytes.Contains(compact, []byte(origin.URL)) ||
		bytes.Contains(compact, []byte(`"root"`)) || bytes.Contains(compact, []byte(`"sha256"`)) {
		t.Fatalf("unexpected file summary payload: %s %v", compact, err)
	}
	t.Logf("%d items: %d -> %d bytes", len(items), len(full), len(compact))
	for _, item := range items {
		if item.ID == preview.Files[0].ID {
			if err = os.Remove(filepath.Join(item.Result.Root, item.Result.RelativePath)); err != nil {
				t.Fatal(err)
			}
		}
	}
	response = httptest.NewRecorder()
	handler.ServeHTTP(response, httptest.NewRequest("GET", path, nil))
	if response.Code != http.StatusNotFound {
		body, _ := io.ReadAll(response.Result().Body)
		t.Fatalf("missing: %d %s", response.Code, body)
	}
}

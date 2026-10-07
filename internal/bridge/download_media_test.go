package bridge_test

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/jpeg"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cry5tallize/xhs_spider_desktop/internal/app"
	"github.com/cry5tallize/xhs_spider_desktop/internal/bridge"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/downloads"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/notes"
	"github.com/cry5tallize/xhs_spider_desktop/internal/platform/paths"
	"github.com/cry5tallize/xhs_spider_desktop/internal/xhsapi"
)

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
		detail, err = s.ImportPayload(ctx, notes.Payload{Raw: []byte(`{}`), Note: xhsapi.Note{ID: "aaaaaaaaaaaaaaaaaaaaaaaa", Title: "local preview", User: xhsapi.NoteUser{ID: "author", Nickname: "preview author"}, Images: []xhsapi.NoteImageInfo{{Index: 0, Variants: []xhsapi.ImageVariant{{URL: origin.URL + "/picture.jpg", Format: "jpg", Scene: "WebDft"}}}}}})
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
	items, err := service.ListTaskItems(ctx, task.ID)
	if err != nil {
		t.Fatal(err)
	}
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

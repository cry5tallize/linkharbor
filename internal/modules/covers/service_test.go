package covers

import (
	"bytes"
	"context"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/notes"
	"github.com/cry5tallize/xhs_spider_desktop/internal/xhsapi"
	"github.com/gen2brain/webp"
	"image"
	"image/png"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestFirstCoverFallsBackAndCompressesWebP(t *testing.T) {
	img := image.NewNRGBA(image.Rect(0, 0, 800, 400))
	var original bytes.Buffer
	if err := png.Encode(&original, img); err != nil {
		t.Fatal(err)
	}
	calls := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls = append(calls, r.URL.Path)
		if r.URL.Path == "/dft" {
			w.WriteHeader(http.StatusGone)
			return
		}
		if r.URL.Path != "/pre" {
			t.Error("fetched another image")
		}
		w.Write(original.Bytes())
	}))
	defer server.Close()
	s := &Service{ctx: context.Background(), client: server.Client()}
	d := notes.Detail{Note: xhsapi.Note{Images: []xhsapi.NoteImageInfo{{Variants: []xhsapi.ImageVariant{{Scene: "WB_PRV", URL: server.URL + "/pre"}, {Scene: "WB_DFT", URL: server.URL + "/dft"}}}, {Variants: []xhsapi.ImageVariant{{Scene: "DFT", URL: server.URL + "/other"}}}}}}
	body, err := s.fetchCover(context.Background(), d)
	if err != nil {
		t.Fatal(err)
	}
	cfg, err := webp.DecodeConfig(bytes.NewReader(body))
	if err != nil || cfg.Width != 640 || cfg.Height != 320 {
		t.Fatal(cfg, err)
	}
	if len(calls) != 2 || calls[0] != "/dft" || calls[1] != "/pre" {
		t.Fatal(calls)
	}
}

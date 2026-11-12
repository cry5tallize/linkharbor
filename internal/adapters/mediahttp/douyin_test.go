package mediahttp

import (
	"context"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/cry5tallize/linkharbor/internal/mediarequest"
	"github.com/cry5tallize/linkharbor/internal/modules/downloads"
)

type dyRoundTrip func(*http.Request) (*http.Response, error)

func (f dyRoundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestDouyinMediaHeadersSurviveCDNRedirect(t *testing.T) {
	e := New(mediarequest.Policy{DouyinUserAgent: "SDK-UA"})
	defer e.Close()
	calls := 0
	e.client.Transport = dyRoundTrip(func(r *http.Request) (*http.Response, error) {
		calls++
		if r.Header.Get("Referer") != "https://www.douyin.com/" || r.Header.Get("User-Agent") != "SDK-UA" || r.Header.Get("Cookie") != "" {
			t.Fatal("incorrect media headers", r.Header)
		}
		if calls == 1 {
			return &http.Response{StatusCode: 302, Header: http.Header{"Location": []string{"https://other-cdn.example.test/result.mp4"}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
		}
		return &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": []string{"video/mp4"}}, ContentLength: 24, Body: io.NopCloser(strings.NewReader("\x00\x00\x00\x18ftypisom\x00\x00\x00\x00isommp42")), Request: r}, nil
	})
	root, err := os.OpenRoot(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer root.Close()
	_, _, _, err = e.request(context.Background(), root, "test.part", "https://v.douyinvod.com/media.mp4", downloads.Item{PlannedItem: downloads.PlannedItem{Kind: downloads.MediaVideo}}, func(downloads.Progress) {})
	if err != nil || calls != 2 {
		t.Fatal(calls, err)
	}
}

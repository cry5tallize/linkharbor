package douyin

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }
func TestShortLinkExpansionIsBoundedAndCredentialFree(t *testing.T) {
	for _, target := range []string{"https://www.douyin.com/video/7433523124836060411", "https://www.douyin.com.evil.test/video/7433523124836060411", "https://v.douyin.com/again/", "https://www.douyin.com/user/MS4wLjABAAAA_TEST"} {
		t.Run(target, func(t *testing.T) {
			e := NewExpander()
			defer e.Close()
			requests := 0
			e.client.Transport = roundTripFunc(func(r *http.Request) (*http.Response, error) {
				requests++
				if r.Header.Get("Cookie") != "" {
					t.Fatal("cookie sent on short link")
				}
				return &http.Response{StatusCode: 302, Header: http.Header{"Location": []string{target}}, Body: io.NopCloser(strings.NewReader("")), Request: r}, nil
			})
			got, err := e.Expand(context.Background(), "https://v.douyin.com/initial/")
			if strings.Contains(target, "/video/") && !strings.Contains(target, "evil.test") {
				if err != nil || got != target {
					t.Fatal(got, err)
				}
			} else if err == nil {
				t.Fatal("invalid expansion accepted", got)
			}
			if requests > 5 {
				t.Fatal("unbounded redirects")
			}
		})
	}
}

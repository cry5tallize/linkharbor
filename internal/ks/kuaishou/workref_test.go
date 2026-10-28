package kuaishou

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

func TestParseWorkInput(t *testing.T) {
	cases := []struct {
		name      string
		input     string
		wantID    string
		wantShort bool
		wantErr   bool
	}{
		{name: "canonical url", input: "https://www.kuaishou.com/short-video/3xabc123def", wantID: "3xabc123def"},
		{name: "url without scheme", input: "www.kuaishou.com/short-video/3xabc123def", wantID: "3xabc123def"},
		{name: "trailing query", input: "https://www.kuaishou.com/short-video/3xabc123def?fid=1&cc=2", wantID: "3xabc123def"},
		{
			// Works opened from a creator's live profile carry the eid first.
			name:   "live site work",
			input:  "https://live.kuaishou.com/u/3xgqbnzwbmekmqm/3x5sis96ki85stk",
			wantID: "3x5sis96ki85stk",
		},
		{
			name:   "live site work with query",
			input:  "https://live.kuaishou.com/u/3xgqbnzwbmekmqm/3x5sis96ki85stk?fid=1&cc=2",
			wantID: "3x5sis96ki85stk",
		},
		{name: "web share page", input: "https://www.kuaishou.com/fw/photo/3xabc123def", wantID: "3xabc123def"},
		{
			// A room link has two segments and is not a work.
			name:    "live room link",
			input:   "https://live.kuaishou.com/u/3xgqbnzwbmekmqm",
			wantErr: true,
		},
		{
			// The real-world shape: the link is buried in a share message.
			name:      "share message",
			input:     "【快手】看看这个 https://v.kuaishou.com/AbCdEf 复制此链接，打开【快手】直接观看！",
			wantShort: true,
		},
		{name: "short link", input: "https://v.kuaishou.com/AbCdEf", wantShort: true},
		{name: "bare id", input: "3xabc123def4567", wantID: "3xabc123def4567"},
		{name: "empty", input: "   ", wantErr: true},
		{name: "unrelated text", input: "美食", wantErr: true},
		{name: "profile link", input: "https://www.kuaishou.com/profile/3xabc", wantErr: true},
		{name: "foreign host", input: "https://example.com/short-video/3xabc123def", wantErr: true},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			ref, err := ParseWorkInput(testCase.input)
			if (err != nil) != testCase.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, testCase.wantErr)
			}
			if testCase.wantErr {
				return
			}
			if ref.ID != testCase.wantID {
				t.Fatalf("id = %q, want %q", ref.ID, testCase.wantID)
			}
			if (ref.ShortURL != "") != testCase.wantShort {
				t.Fatalf("short url = %q, wantShort %v", ref.ShortURL, testCase.wantShort)
			}
			if ref.ID != "" && ref.URL != wwwOrigin+"/short-video/"+ref.ID {
				t.Fatalf("url = %q", ref.URL)
			}
		})
	}
}

// redirectingClient builds a client whose transport sends every host to one
// local TLS server, so a cross-host redirect can be exercised offline.
func redirectingClient(t *testing.T, handler http.Handler) *Client {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	target, err := url.Parse(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	c, err := NewClient(Config{})
	if err != nil {
		t.Fatal(err)
	}
	transport := server.Client().Transport
	c.http.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		local := req.Clone(req.Context())
		local.URL.Scheme, local.URL.Host = target.Scheme, target.Host
		response, err := transport.RoundTrip(local)
		if response != nil {
			// Keep the original (kuaishou) URL visible to the caller.
			response.Request = req
		}
		return response, err
	})
	return c
}

func TestResolveWorkInputFollowsRedirect(t *testing.T) {
	const id = "3xresolved123"
	c := redirectingClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/short-video/") {
			io.WriteString(w, "<html>ok</html>")
			return
		}
		http.Redirect(w, r, "https://www.kuaishou.com/short-video/"+id, http.StatusFound)
	}))

	ref, err := c.ResolveWorkInput(context.Background(), "https://v.kuaishou.com/AbCdEf")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if ref.ID != id || ref.URL != wwwOrigin+"/short-video/"+id {
		t.Fatalf("unexpected ref %+v", ref)
	}
}

func TestResolveWorkInputFindsIDInBody(t *testing.T) {
	const id = "3xbody456"
	// Some share pages render the canonical link instead of redirecting.
	c := redirectingClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `<html><a href="https://www.kuaishou.com/short-video/`+id+`">open</a></html>`)
	}))

	ref, err := c.ResolveWorkInput(context.Background(), "https://v.kuaishou.com/ZzZz")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if ref.ID != id {
		t.Fatalf("id = %q, want %q", ref.ID, id)
	}
}

func TestResolveWorkInputReportsUnresolvableLink(t *testing.T) {
	c := redirectingClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, "<html>nothing here</html>")
	}))
	if _, err := c.ResolveWorkInput(context.Background(), "https://v.kuaishou.com/Nowhere"); err == nil {
		t.Fatal("an unresolvable share link must be an error")
	}
}

func TestResolveWorkInputSkipsNetworkWhenIDIsKnown(t *testing.T) {
	calls := 0
	c := redirectingClient(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		io.WriteString(w, "<html></html>")
	}))
	ref, err := c.ResolveWorkInput(context.Background(), "3xdirect123")
	if err != nil {
		t.Fatalf("resolve: %v", err)
	}
	if ref.ID != "3xdirect123" || calls != 0 {
		t.Fatalf("ref=%+v calls=%d, a bare ID must not hit the network", ref, calls)
	}
}

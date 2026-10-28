package kuaishou

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// Only tests route requests to a local TLS server; production URLs stay fixed.
func localClient(t *testing.T, config Config, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	target, _ := url.Parse(server.URL)
	c, err := NewClient(config)
	if err != nil {
		t.Fatal(err)
	}
	transport := server.Client().Transport
	c.http.Transport = roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Host != "live.kuaishou.com" && req.URL.Host != "www.kuaishou.com" {
			t.Errorf("unexpected outbound host %s", req.URL.Host)
			return nil, errors.New("unexpected host")
		}
		local := req.Clone(req.Context())
		local.URL.Scheme, local.URL.Host = target.Scheme, target.Host
		resp, err := transport.RoundTrip(local)
		if resp != nil {
			resp.Request = req
		}
		return resp, err
	})
	return c
}

func TestUserInfoRequestAndRawHTTPError(t *testing.T) {
	body := "{\"denied\":true}\r\n"
	c := localClient(t, Config{Cookie: "session=test"}, func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if r.Method != http.MethodGet || r.URL.Path != "/live_api/baseuser/userinfo/byid" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL)
		}
		// The endpoint is on the live signature whitelist, so a real browser
		// attaches a token here. An empty token is itself a bot signal.
		if query.Get("principalId") != "test_123" || query.Get("caver") != "2" ||
			!strings.HasPrefix(query.Get("__NS_hxfalcon"), "HUDR_") {
			t.Errorf("unexpected query %q", r.URL.RawQuery)
		}
		if r.Header.Get("Cookie") != "session=test" || r.Header.Get("Referer") != origin+"/" ||
			r.Header.Get("User-Agent") != ChromeProfile().UserAgent {
			t.Error("missing request headers")
		}
		if r.Header.Get("Origin") != "" {
			t.Error("a GET must not carry Origin")
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusForbidden)
		io.WriteString(w, body)
	})
	user, err := c.GetUserInfo(context.Background(), "test_123")
	if err == nil || user == nil || user.IsLive != nil || user.Response == nil || user.Response.StatusCode != 403 || string(user.Response.Body) != body {
		t.Fatalf("user=%+v err=%v", user, err)
	}
}

func TestFetchWorkflow(t *testing.T) {
	for _, tc := range []struct {
		name, cookie, userBody, page string
		check                        bool
		wantCalls                    int
		wantLive                     *bool
		wantErr                      bool
	}{
		{"no cookie", "", "", livePage, true, 1, boolPtr(true), false},
		{"offline", "session=test", `{"data":{"result":1,"userInfo":{"name":"offline","living":false}}}`, "", true, 1, boolPtr(false), false},
		{"live", "session=test", `{"data":{"result":1,"userInfo":{"living":true}}}`, livePage, true, 2, boolPtr(true), false},
		{"risk", "session=test", `{"data":{"result":2,"userInfo":{"living":false}}}`, "", true, 1, nil, true},
		{"skip precheck", "session=test", "", livePage, false, 1, boolPtr(true), false},
		{"bad page", "session=test", "", "<html>denied</html>", false, 1, nil, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			c := localClient(t, Config{Cookie: tc.cookie, SkipUserInfo: !tc.check}, func(w http.ResponseWriter, r *http.Request) {
				calls++
				if r.Header.Get("User-Agent") != ChromeProfile().UserAgent || r.Header.Get("Referer") != origin+"/" {
					t.Error("unexpected browser headers")
				}
				if r.Header.Get("Origin") != "" || r.Header.Get("Content-Type") != "" {
					t.Error("a GET must not carry Origin or Content-Type")
				}
				if r.Header.Get("Cookie") != tc.cookie {
					t.Error("cookie not applied consistently")
				}
				if strings.Contains(r.URL.Path, "userinfo") {
					io.WriteString(w, tc.userBody)
				} else {
					io.WriteString(w, tc.page)
				}
			})
			info, err := c.FetchLive(context.Background(), origin+"/u/123/?source=test")
			if (err != nil) != tc.wantErr || calls != tc.wantCalls || len(info.Responses) != calls {
				t.Fatalf("info=%+v err=%v calls=%d", info, err, calls)
			}
			if (info.IsLive == nil) != (tc.wantLive == nil) || (tc.wantLive != nil && *info.IsLive != *tc.wantLive) {
				t.Fatalf("unexpected live status %+v", info)
			}
			if info.LiveURL != origin+"/u/123" {
				t.Fatalf("unexpected canonical URL %s", info.LiveURL)
			}
		})
	}
}

func boolPtr(value bool) *bool { return &value }

func TestGetUserInfo(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		live       *bool
	}{
		{"live", `{"data":{"result":1,"userInfo":{"name":"anchor","living":true}}}`, boolPtr(true)},
		{"offline", `{"data":{"result":1,"userInfo":{"name":"anchor","living":false}}}`, boolPtr(false)},
		{"numeric live", `{"data":{"result":1,"userInfo":{"name":"anchor","living":1}}}`, boolPtr(true)},
		{"numeric offline", `{"data":{"result":1,"userInfo":{"name":"anchor","living":0}}}`, boolPtr(false)},
		{"business failure", `{"data":{"result":2,"userInfo":{"living":false}}}`, nil},
		{"missing status", `{"data":{"result":1,"userInfo":{}}}`, nil},
		{"login page", `<html>login required</html>`, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := localClient(t, Config{}, func(w http.ResponseWriter, r *http.Request) {
				io.WriteString(w, tc.body)
			})
			user, err := c.GetUserInfo(context.Background(), "test")
			if (err != nil) != (tc.live == nil) || user == nil || user.Response == nil || string(user.Response.Body) != tc.body {
				t.Fatalf("user=%+v err=%v", user, err)
			}
			if (user.IsLive == nil) != (tc.live == nil) || (tc.live != nil && (*user.IsLive != *tc.live || user.Name != "anchor")) {
				t.Fatalf("unexpected user status: %+v", user)
			}
		})
	}
}

func TestFetchLiveAllStreams(t *testing.T) {
	page := "<script>window.__INITIAL_STATE__=" + string(multiCodecFixture(t)) + ";</script>"
	for _, cookie := range []string{"", "session=test"} {
		t.Run(cookie, func(t *testing.T) {
			calls := 0
			c := localClient(t, Config{Cookie: cookie}, func(w http.ResponseWriter, r *http.Request) {
				calls++
				if strings.Contains(r.URL.Path, "userinfo") {
					io.WriteString(w, `{"data":{"result":1,"userInfo":{"name":"precheck","living":true}}}`)
				} else {
					io.WriteString(w, page)
				}
			})
			info, err := c.FetchLive(context.Background(), origin+"/u/synthetic")
			wantCalls := 1
			if cookie != "" {
				wantCalls = 2
			}
			if err != nil || info == nil || info.IsLive == nil || !*info.IsLive || info.AnchorName != "broadcaster" || len(info.FLVURLList) != 10 || info.M3U8URL == "" || info.Poster == "" || calls != wantCalls || len(info.Responses) != wantCalls {
				t.Fatalf("info=%+v err=%v calls=%d", info, err, calls)
			}
			stream, err := SelectStream(info, SelectionOptions{Codec: "h265", Quality: QualitySuper})
			if err != nil || stream.Codec != "hevc" || stream.RecordURL != "https://cdn.example/hevc-super.flv" || stream.Quality == nil || *stream.Quality != QualitySuper || stream.SelectionMode != "platform" || calls != wantCalls {
				t.Fatalf("stream=%+v err=%v calls=%d", stream, err, calls)
			}
			stream, err = SelectStream(info, SelectionOptions{})
			if err != nil || stream.RecordURL != "https://cdn.example/hevc-4k.flv" || stream.Quality == nil || *stream.Quality != QualityAuto || stream.QualityType != "UHD_4K" || calls != wantCalls {
				t.Fatalf("default stream=%+v err=%v calls=%d", stream, err, calls)
			}
		})
	}
}

func TestFetchLiveRetainsPrecheckName(t *testing.T) {
	for _, page := range []string{strings.Replace(livePage, "test anchor", "", 1), "<html>denied</html>"} {
		c := localClient(t, Config{Cookie: "session=test"}, func(w http.ResponseWriter, r *http.Request) {
			if strings.Contains(r.URL.Path, "userinfo") {
				io.WriteString(w, `{"data":{"result":1,"userInfo":{"name":"precheck","living":true}}}`)
			} else {
				io.WriteString(w, page)
			}
		})
		info, err := c.FetchLive(context.Background(), origin+"/u/test")
		wantErr := !strings.Contains(page, "__INITIAL_STATE__")
		if (err != nil) != wantErr || info.AnchorName != "precheck" || len(info.Responses) != 2 || (info.IsLive == nil) != wantErr {
			t.Fatalf("info=%+v err=%v", info, err)
		}
	}
}

func TestFetchLiveFailureStages(t *testing.T) {
	for _, tc := range []struct {
		name, userBody                string
		userStatus, pageStatus, calls int
		anchor                        string
	}{
		{"precheck HTTP error", `{"data":{"result":1,"userInfo":{"name":"anchor","living":true}}}`, 403, 200, 1, ""},
		{"precheck business error", `{"data":{"result":2,"userInfo":{"name":"anchor","living":false}}}`, 200, 200, 1, "anchor"},
		{"precheck unknown status", `{"data":{"result":1,"userInfo":{"name":"anchor","living":null}}}`, 200, 200, 1, "anchor"},
		{"page HTTP error", `{"data":{"result":1,"userInfo":{"name":"anchor","living":true}}}`, 200, 403, 2, "anchor"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			calls := 0
			c := localClient(t, Config{Cookie: "session=test"}, func(w http.ResponseWriter, r *http.Request) {
				calls++
				if strings.Contains(r.URL.Path, "userinfo") {
					w.WriteHeader(tc.userStatus)
					io.WriteString(w, tc.userBody)
				} else {
					w.WriteHeader(tc.pageStatus)
					io.WriteString(w, livePage)
				}
			})
			info, err := c.FetchLive(context.Background(), origin+"/u/test")
			if err == nil || info.IsLive != nil || info.AnchorName != tc.anchor || len(info.Responses) != tc.calls || calls != tc.calls || len(info.FLVURLList) != 0 || info.M3U8URL != "" {
				t.Fatalf("info=%+v err=%v calls=%d", info, err, calls)
			}
			if string(info.Responses[0].Body) != tc.userBody || (tc.calls == 2 && string(info.Responses[1].Body) != livePage) {
				t.Fatal("failure response body lost")
			}
		})
	}
}

func TestFetchLiveCancellationDuringPage(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	c := localClient(t, Config{Cookie: "session=test"}, func(w http.ResponseWriter, r *http.Request) {
		if strings.Contains(r.URL.Path, "userinfo") {
			io.WriteString(w, `{"data":{"result":1,"userInfo":{"name":"anchor","living":true}}}`)
			return
		}
		cancel()
		<-r.Context().Done()
	})
	info, err := c.FetchLive(ctx, origin+"/u/test")
	if !errors.Is(err, context.Canceled) || info.IsLive != nil || info.AnchorName != "anchor" || len(info.Responses) != 1 {
		t.Fatalf("info=%+v err=%v", info, err)
	}
}

func TestCancellationAndRedirect(t *testing.T) {
	c := localClient(t, Config{Cookie: "secret=test"}, func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://other.example/login", http.StatusFound)
	})
	user, err := c.GetUserInfo(context.Background(), "123")
	if err == nil || user == nil || user.Response == nil || user.Response.StatusCode != 302 || !strings.Contains(string(user.Response.Body), "other.example") {
		t.Fatalf("redirect user=%+v err=%v", user, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	user, err = c.GetUserInfo(ctx, "123")
	if !errors.Is(err, context.Canceled) || user == nil || user.Response != nil || user.IsLive != nil {
		t.Fatalf("cancel user=%+v err=%v", user, err)
	}
}

func TestRedirectLimitPreservesResponse(t *testing.T) {
	calls := 0
	c := localClient(t, Config{}, func(w http.ResponseWriter, r *http.Request) {
		calls++
		http.Redirect(w, r, origin+"/loop", http.StatusFound)
	})
	user, err := c.GetUserInfo(context.Background(), "123")
	if err == nil || user == nil || user.Response == nil || user.Response.StatusCode != 302 || len(user.Response.Body) == 0 || calls != 10 {
		t.Fatalf("user=%+v err=%v calls=%d", user, err, calls)
	}
}

func TestRoomURLAndConfig(t *testing.T) {
	for _, input := range []string{origin + "/u/abc", origin + "/profile/abc/?foo=bar#fragment"} {
		got, uid, err := normalizeRoomURL(input)
		if err != nil || uid != "abc" || strings.ContainsAny(got, "?#") {
			t.Fatalf("url=%q uid=%q err=%v", got, uid, err)
		}
	}
	for _, input := range []string{"abc", "http://live.kuaishou.com/u/123", "https://evil.example/u/123", origin + "/u/", origin + "/u/a/b", origin + "/u/a%2fb"} {
		if _, _, err := normalizeRoomURL(input); err == nil {
			t.Fatalf("accepted invalid room URL %q", input)
		}
	}
	for _, config := range []Config{{Timeout: -time.Second}, {Cookie: "foo\r\nbar"}, {ProxyAddr: "socks5://localhost:1080"}, {ProxyAddr: "http://"}} {
		if _, err := NewClient(config); err == nil {
			t.Fatalf("accepted invalid config")
		}
	}
	c, err := NewClient(Config{ProxyAddr: "127.0.0.1:7890"})
	if err != nil {
		t.Fatal(err)
	}
	proxy, err := c.http.Transport.(*http.Transport).Proxy(&http.Request{URL: &url.URL{Scheme: "https", Host: "example.test"}})
	if err != nil || proxy.String() != "http://127.0.0.1:7890" || c.http.Timeout != 20*time.Second {
		t.Fatalf("proxy=%v err=%v", proxy, err)
	}
	if _, err := c.GetUserInfo(context.Background(), "a&b=1"); err == nil {
		t.Fatal("accepted invalid user ID")
	}
}

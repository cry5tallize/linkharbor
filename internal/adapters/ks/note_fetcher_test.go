package ks

import (
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/cry5tallize/xhs_spider_desktop/internal/ks/kuaishou"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/accounts"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/notes"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
)

// fakeAccounts is a single usable credential, enough for the session manager.
type fakeAccounts struct {
	cookie  string
	version int64
}

func (f fakeAccounts) SessionAccount(context.Context, string) (accounts.Account, error) {
	return accounts.Account{ID: "account", Platform: site.Kuaishou, Enabled: true, HasCookie: true, CredentialVersion: f.version}, nil
}

func (f fakeAccounts) ReadCookie(context.Context, string) (string, int64, error) {
	return f.cookie, f.version, nil
}

// route answers one request and records it.
type route struct {
	seen  []string
	reply func(*http.Request) (int, string)
}

func (r *route) RoundTrip(request *http.Request) (*http.Response, error) {
	r.seen = append(r.seen, request.Method+" "+request.URL.Host+request.URL.Path)
	status, body := r.reply(request)
	return &http.Response{
		StatusCode: status,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(body)),
		Request:    request,
	}, nil
}

func newTestSessions(t *testing.T, r *route) *Sessions {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	// A high rate keeps the token bucket out of the way; the default is one
	// request per second and would make these tests slow.
	sessions := NewSessions(ctx, fakeAccounts{cookie: "kuaishou.server.webday7_st=t; kwfv1=FP", version: 1}, Settings{RequestsPerSecond: 1000})
	sessions.newTransport = func() (http.RoundTripper, error) { return r, nil }
	return sessions
}

const videoDetail = `{"data":{"visionVideoDetail":{"status":1,` +
	`"author":{"id":"3xau","name":"anchor","headerUrl":"https://a/1"},` +
	`"photo":{"id":"3xabc123","caption":"hello","duration":15000,` +
	`"likeCount":"1.2万","timestamp":1700000000000,` +
	`"manifest":{"adaptationSet":[{"representation":[{"url":"https://v/1.flv",` +
	`"qualityType":"HIGH","width":720,"height":1280,"avgBitrate":2000}]}]}}}}}`
const imageSetRefusal = `{"data":{"visionVideoDetail":{"status":1040,"photo":{}}}}`
const liveImageSet = `{"data":{"currentWork":{"id":"3xabc123",` +
	`"poster":"https://p/cover.jpg","width":1350,"height":2400,` +
	`"counts":{"like":3085},` +
	`"author":{"id":"3xau","name":"anchor","avatar":"https://p/a.jpg"},` +
	`"imgUrls":["http://p3/0.webp","http://p3/1.webp"],` +
	`"imgSizes":[{"w":1080,"h":1920},{"w":1080,"h":1440}]}},"result":1}`

func TestFetchWorkReadsTheVideoDetailEndpoint(t *testing.T) {
	r := &route{reply: func(request *http.Request) (int, string) {
		if request.URL.Host != "www.kuaishou.com" || request.URL.Path != "/graphql" {
			t.Fatalf("unexpected request %s %s", request.Method, request.URL)
		}
		return 200, videoDetail
	}}
	fetcher := NoteFetcher{Sessions: newTestSessions(t, r)}

	result, err := fetcher.FetchWork(context.Background(), "account", parseRef(t, "3xabc123"))
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if result.Note.ID != "3xabc123" || result.Note.Type != "video" {
		t.Fatalf("unexpected note %+v", result.Note)
	}
	if result.Note.Title != "hello" || result.Note.User.Nickname != "anchor" {
		t.Fatalf("caption or author lost: %+v", result.Note)
	}
	if result.Note.Video == nil || len(result.Note.Video.Streams) != 1 || result.Note.Video.Streams[0].URL != "https://v/1.flv" {
		t.Fatalf("streams lost: %+v", result.Note.Video)
	}
	if result.AccountID != "account" || result.CredentialVersion != 1 {
		t.Fatalf("provenance lost: %q %d", result.AccountID, result.CredentialVersion)
	}
	if len(result.Warnings) != 0 {
		t.Fatalf("a video detail needs no warning: %v", result.Warnings)
	}
	// The snapshot keeps what the platform actually sent, not a re-encoding.
	if !strings.Contains(string(result.Raw), `"visionVideoDetail"`) {
		t.Fatalf("raw payload replaced: %s", result.Raw)
	}
	if len(r.seen) != 1 {
		t.Fatalf("a video must cost one request: %v", r.seen)
	}
}

func TestFetchWorkFallsBackToTheLiveEndpointForImageSets(t *testing.T) {
	r := &route{reply: func(request *http.Request) (int, string) {
		if request.URL.Path == "/graphql" {
			return 200, imageSetRefusal
		}
		if request.URL.Host == "live.kuaishou.com" && request.URL.Path == "/live_api/profile/feedbyid" {
			return 200, liveImageSet
		}
		t.Fatalf("unexpected request %s %s", request.Method, request.URL)
		return 500, ""
	}}
	fetcher := NoteFetcher{Sessions: newTestSessions(t, r)}

	result, err := fetcher.FetchWork(context.Background(), "account", parseRef(t, "3xabc123"))
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if result.Note.Type != "normal" {
		t.Fatalf("an image set maps to the canonical normal kind: %q", result.Note.Type)
	}
	if len(result.Note.Images) != 2 || result.Note.Images[1].Variants[0].URL != "http://p3/1.webp" {
		t.Fatalf("images lost: %+v", result.Note.Images)
	}
	if len(result.Warnings) == 0 || !strings.Contains(result.Warnings[0], "直播站") {
		t.Fatalf("the extra request must be explained: %v", result.Warnings)
	}
	// The live payload has no caption; the snapshot says so instead of guessing.
	if len(result.Warnings) < 2 || !strings.Contains(result.Warnings[1], "标题") {
		t.Fatalf("the missing caption must be reported: %v", result.Warnings)
	}
	if !strings.Contains(string(result.Raw), `"currentWork"`) {
		t.Fatalf("the snapshot must keep the live payload: %s", result.Raw)
	}
	if len(r.seen) != 2 {
		t.Fatalf("an image set costs two requests: %v", r.seen)
	}
}

// TestFetchWorkReportsAMissingWWWSessionAsAnAccountProblem pins the distinction
// that matters most: 109 is not an expired cookie.
func TestFetchWorkReportsAMissingWWWSessionAsAnAccountProblem(t *testing.T) {
	r := &route{reply: func(request *http.Request) (int, string) {
		if request.URL.Path == "/graphql" {
			return 200, imageSetRefusal
		}
		return 200, `{"result":109,"error_msg":"need login"}`
	}}
	fetcher := NoteFetcher{Sessions: newTestSessions(t, r)}

	_, err := fetcher.FetchWork(context.Background(), "account", parseRef(t, "3xabc123"))
	var failure *notes.Failure
	if !errors.As(err, &failure) {
		t.Fatalf("want a typed failure, got %v", err)
	}
	if failure.Kind != notes.ErrorAccount {
		t.Fatalf("109 must map to an account problem, not an invalid credential: %d", failure.Kind)
	}
	if !strings.Contains(failure.Message, "www") {
		t.Fatalf("the message must name the missing session: %q", failure.Message)
	}
	if failure.Retryable {
		t.Fatal("a missing session is not fixed by retrying")
	}
}

func TestProbeCheckCookie(t *testing.T) {
	probe := AccountProbe{}
	for name, testCase := range map[string]struct {
		cookie string
		ok     bool
	}{
		"www ticket":     {"kuaishou.server.webday7_st=abc; kwfv1=FP", true},
		"live ticket":    {"kuaishou.live.web_st=abc", true},
		"path scoped":    {"_ph=1; kuaishou.server.webday7_ph=2; kuaishou.server.webday7_st=abc", true},
		"no session":     {"kwfv1=FP; did=web_1", false},
		"empty":          {"   ", false},
		"several lines":  {"kuaishou.server.webday7_st=a\ncookie2=b", false},
		"unrelated only": {"a1=x; web_session=y", false},
	} {
		err := probe.CheckCookie(site.Kuaishou, testCase.cookie)
		if testCase.ok && err != nil {
			t.Fatalf("%s: want accepted, got %v", name, err)
		}
		if !testCase.ok && err == nil {
			t.Fatalf("%s: want rejected", name)
		}
	}
}

// parseRef resolves a bare photo ID without touching the network.
func parseRef(t *testing.T, id string) kuaishou.WorkRef {
	t.Helper()
	parsed, err := kuaishou.ParseWorkInput(id)
	if err != nil {
		t.Fatalf("parse %q: %v", id, err)
	}
	return parsed
}

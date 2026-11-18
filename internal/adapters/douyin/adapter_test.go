package douyin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"math"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	http "github.com/bogdanfinn/fhttp"
	tlsclient "github.com/bogdanfinn/tls-client"
	"github.com/cry5tallize/linkharbor/internal/content"
	"github.com/cry5tallize/linkharbor/internal/modules/accounts"
	"github.com/cry5tallize/linkharbor/internal/modules/downloads"
	"github.com/cry5tallize/linkharbor/internal/modules/notes"
	"github.com/cry5tallize/linkharbor/internal/modules/search"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
	"github.com/cry5tallize/linkharbor/internal/modules/userspace"
	dysdk "github.com/cry5tallize/linkharbor/internal/platform/douyin"
)

type accountFixture struct{ version atomic.Int64 }

func (f *accountFixture) SessionAccount(context.Context, string) (accounts.Account, error) {
	return accounts.Account{Platform: site.Douyin, Enabled: true, HasCookie: true, CredentialVersion: f.version.Load()}, nil
}

func TestConversionRejectsMissingMediaWithoutInventingFields(t *testing.T) {
	for _, body := range []string{`{"aweme_id":"7433523124836060411"}`, `{"aweme_id":"7433523124836060411","is_ads":true,"video":{"play_addr":{"url_list":["https://v.douyinvod.com/a.mp4"]}}}`, `{"aweme_id":"7433523124836060411","images":[{}]}`} {
		var a dysdk.Aweme
		_ = json.Unmarshal([]byte(body), &a)
		if _, _, err := Note(&a, []byte(body)); err == nil {
			t.Fatal("empty/advertised work accepted", body)
		}
	}
	if millis(dysdk.FlexInt64(math.MaxInt64)) != nil {
		t.Fatal("timestamp overflow")
	}
	raw := fixtureWorks(t)[0]
	var a dysdk.Aweme
	_ = json.Unmarshal(raw, &a)
	a.Author = nil
	n, warnings, err := Note(&a, raw)
	if err != nil || n.User.ID != "" || len(warnings) == 0 {
		t.Fatal("invented author identity", n.User, warnings, err)
	}
}
func (f *accountFixture) ReadCookie(context.Context, string) (string, int64, error) {
	return "sessionid=synthetic; UIFID=offline", f.version.Load(), nil
}

type httpFixture struct {
	tlsclient.HttpClient
	handle func(*http.Request) (*http.Response, error)
	closed atomic.Int64
}

func (f *httpFixture) Do(r *http.Request) (*http.Response, error) { return f.handle(r) }
func (f *httpFixture) Close()                                     { f.closed.Add(1) }
func response(body string) *http.Response {
	return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body))}
}
func fixtureWorks(t *testing.T) []json.RawMessage {
	t.Helper()
	raw, e := os.ReadFile("../../testkit/douyinfixture/works.json")
	if e != nil {
		t.Fatal(e)
	}
	var works []json.RawMessage
	if e = json.Unmarshal(raw, &works); e != nil {
		t.Fatal(e)
	}
	return works
}
func testSessions(t *testing.T, handler func(*http.Request) (*http.Response, error)) (*Sessions, *accountFixture, *httpFixture) {
	t.Helper()
	source := &accountFixture{}
	source.version.Store(1)
	transport := &httpFixture{handle: func(r *http.Request) (*http.Response, error) {
		if r.URL.Path == "/aweme/v1/web/query/user" {
			return response(`{"id":"1234567890123456789"}`), nil
		}
		return handler(r)
	}}
	s := NewSessions(context.Background(), source)
	s.interval = 0
	s.newClient = func(cookie string) (*dysdk.Client, error) {
		c, e := dysdk.New(dysdk.Config{Cookie: cookie, HTTPClient: transport, Logger: dysdk.NewNoopLogger(), DisableDynamicMSToken: true})
		if e == nil {
			c.SetMSToken("offline-token")
		}
		return c, e
	}
	t.Cleanup(func() { s.Close() })
	return s, source, transport
}

func TestDetailPreservesMediaAndCreatesStableCatalog(t *testing.T) {
	for _, raw := range fixtureWorks(t) {
		var a dysdk.Aweme
		_ = json.Unmarshal(raw, &a)
		s, _, _ := testSessions(t, func(r *http.Request) (*http.Response, error) {
			if r.URL.Path != "/aweme/v1/web/aweme/detail/" {
				t.Fatalf("unexpected path %s", r.URL.Path)
			}
			if r.URL.Query().Get("aweme_id") != a.AwemeID.String() || r.URL.Query().Get("a_bogus") == "" || r.URL.Query().Get("x-secsdk-web-signature") == "" {
				t.Fatal("identity or SDK signatures missing")
			}
			return response(`{"status_code":0,"aweme_detail":` + string(raw) + `}`), nil
		})
		p, e := (NoteFetcher{Sessions: s}).FetchNote(context.Background(), "account", site.Douyin, content.NoteRef{ID: a.AwemeID.String()})
		if e != nil {
			t.Fatal(e)
		}
		if p.Platform != site.Douyin || p.CredentialVersion != 1 || len(p.Raw) == 0 || p.Note.User.ID != "MS4wLjABAAAA_OFFLINE" {
			t.Fatalf("context lost: %+v", p)
		}
		d := notes.NewSnapshot(p)
		catalog := downloads.Catalog(d)
		again := downloads.Catalog(d)
		b, _ := json.Marshal(catalog)
		c, _ := json.Marshal(again)
		if string(b) != string(c) || len(catalog.Candidates) == 0 {
			t.Fatal("unstable or empty catalog")
		}
		if p.Note.Type == "video" {
			if len(p.Note.Video.Streams) != 2 || len(p.Note.Video.Streams[1].BackupURLs) != 1 || p.Note.Interactions.Likes == nil || *p.Note.Interactions.Likes != 0 || p.Note.Interactions.Collections != nil {
				t.Fatal("video renditions/statistics lost")
			}
			if covers := p.Note.Video.CoverVariants; len(covers) == 0 || covers[0].URL != "https://p.douyinpic.com/cover.jpg" {
				t.Fatalf("platform poster lost: %+v", covers)
			}
		}
		if len(a.Images) == 2 && len(p.Note.Images[0].Variants[0].BackupURLs) != 1 {
			t.Fatal("image backup lost")
		}
		if a.AwemeID.String() == "7433523124836060413" && (!p.Note.HasLivePhoto || len(p.Note.Images[0].MotionStreams) != 1) {
			t.Fatal("live media lost")
		}
	}
}

func TestSessionsRetireAfterLastLeaseAndCancelWaiters(t *testing.T) {
	s, source, transport := testSessions(t, func(*http.Request) (*http.Response, error) { t.Fatal("unexpected network"); return nil, nil })
	lease, e := s.Acquire(context.Background(), "account")
	if e != nil {
		t.Fatal(e)
	}
	done, e := lease.Request()
	if e != nil {
		t.Fatal(e)
	}
	source.version.Store(2)
	s.Invalidate("account")
	select {
	case <-lease.Context.Done():
	case <-time.After(time.Second):
		t.Fatal("old lease not canceled")
	}
	if transport.closed.Load() != 0 {
		t.Fatal("transport closed under active lease")
	}
	done()
	lease.Release()
	if transport.closed.Load() != 1 {
		t.Fatal("retired transport leaked")
	}
	next, e := s.Acquire(context.Background(), "account")
	if e != nil || next.Version != 2 {
		t.Fatal(e)
	}
	next.Release()
	if _, _, e = s.begin(context.Background(), site.Douyin, "account", 1); e == nil {
		t.Fatal("old version accepted")
	}
}

func TestUserAndSearchCursorMapping(t *testing.T) {
	work := fixtureWorks(t)[0]
	s, _, _ := testSessions(t, func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/aweme/v1/web/aweme/post/":
			if r.URL.Query().Get("count") != "18" {
				t.Fatal("changed SDK page size")
			}
			return response(`{"status_code":0,"aweme_list":[` + string(work) + `],"max_cursor":"9007199254740993","has_more":1}`), nil
		case "/aweme/v1/web/general/search/single/":
			q := r.URL.Query()
			if q.Get("offset") != "31" || q.Get("search_id") != "search-old" || !strings.Contains(q.Get("filter_selected"), `"publish_time":"7"`) || !strings.Contains(q.Get("filter_selected"), `"content_type":"1"`) {
				t.Fatalf("wrong search parameters: %s", q)
			}
			return response(`{"status_code":0,"cursor":70,"has_more":1,"log_pb":{"impr_id":"search-new"},"data":[{"type":4,"user_list":[]},{"type":1,"aweme_info":` + string(work) + `}]}`), nil
		}
		t.Fatalf("unexpected API %s", r.URL.Path)
		return nil, nil
	})
	page, e := (SpaceFetcher{Sessions: s}).Fetch(context.Background(), site.Douyin, "account", 1, content.UserRef{ID: "MS4wLjABAAAA_OFFLINE"}, userspace.Posted, "")
	if e != nil || !page.HasMore || page.Cursor != "9007199254740993" || len(page.Items) != 1 {
		t.Fatal(page, e)
	}
	if _, e = (SpaceFetcher{Sessions: s}).Fetch(context.Background(), site.Douyin, "account", 1, content.UserRef{}, userspace.Collected, ""); e == nil {
		t.Fatal("collected accepted")
	}
	result, e := (SearchFetcher{Sessions: s}).Fetch(context.Background(), "account", 1, "test", search.FetchOptions{Cursor: "31", SearchID: "search-old", Page: 2, PageSize: 20, Sort: search.SortLatest, Kind: 1, Time: 2})
	if e != nil || result.NextCursor != "70" || result.SearchID != "search-new" || len(result.Items) != 1 {
		t.Fatal(result, e)
	}
	if _, e = searchOptions(search.FetchOptions{Sort: search.SortComments}); e == nil {
		t.Fatal("unsupported sort accepted")
	}
}

func TestHTTPFailuresAndCookieValidation(t *testing.T) {
	for _, status := range []int{401, 403, 429, 500} {
		t.Run(string(rune(status)), func(t *testing.T) {
			s, _, _ := testSessions(t, func(*http.Request) (*http.Response, error) { r := response(`{}`); r.StatusCode = status; return r, nil })
			_, e := (NoteFetcher{Sessions: s}).FetchNote(context.Background(), "account", site.Douyin, content.NoteRef{ID: "7433523124836060411"})
			var f *notes.Failure
			if !errors.As(e, &f) || f.HTTPStatus != status {
				t.Fatal(e)
			}
		})
	}
	p := AccountProbe{}
	if p.CheckCookie(site.Douyin, "sessionid=x; UIFID=y") != nil {
		t.Fatal("valid format rejected")
	}
	if p.CheckCookie(site.Douyin, "sessionid=x") == nil {
		t.Fatal("missing UIFID accepted")
	}
}

func TestAccountProbeBindsNumericUIDToSecUID(t *testing.T) {
	s, _, _ := testSessions(t, func(r *http.Request) (*http.Response, error) {
		switch r.URL.Path {
		case "/aweme/v1/web/query/user/":
			return response(`{"user_uid":"1234567890123456789"}`), nil
		case "/web/api/media/user/info/":
			return response(`{"user":{"sec_uid":"MS4wLjABAAAA_TEST"}}`), nil
		case "/aweme/v1/web/user/profile/other/":
			return response(`{"status_code":0,"user":{"uid":"1234567890123456789","sec_uid":"MS4wLjABAAAA_TEST","nickname":"测试账号"}}`), nil
		}
		t.Fatalf("unexpected account API %s", r.URL.Path)
		return nil, nil
	})
	identity, status, version, err := (AccountProbe{Sessions: s}).CheckAccount(context.Background(), "account", site.Douyin)
	if err != nil || identity.UserID != "MS4wLjABAAAA_TEST" || identity.Nickname != "测试账号" || status != accounts.Valid || version != 1 {
		t.Fatal(identity, status, version, err)
	}
}

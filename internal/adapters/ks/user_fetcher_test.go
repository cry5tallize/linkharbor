package ks

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/cry5tallize/xhs_spider_desktop/internal/ks/kuaishou"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/notes"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
	"github.com/cry5tallize/xhs_spider_desktop/internal/xhsapi"
)

// profileFeed is the shape /rest/v/profile/feed answers for a creator's works.
const profileFeed = `{"result":1,"pcursor":"next","feeds":[` +
	`{"photo":{"id":"3xaaa111","caption":"第一个作品","timestamp":1700000000000,` +
	`"photoUrl":"https://v/1.mp4","likeCount":12},` +
	`"author":{"id":"3xau222","name":"作者名","headerUrl":"https://a/1.png"}},` +
	`{"photo":{"id":"3xbbb222","caption":"","timestamp":1700000000001,` +
	`"imgUrls":["http://p3/0.webp"]},` +
	`"author":{"id":"3xau222","name":"作者名","headerUrl":"https://a/1.png"}}]}`

func newTestExpander(t *testing.T, r *route) *Expander {
	t.Helper()
	expander := NewExpander(Settings{RequestsPerSecond: 1000})
	expander.newTransport = func() (http.RoundTripper, error) { return r, nil }
	t.Cleanup(func() { _ = expander.Close() })
	return expander
}

func TestExpandKeepsAWorkLinkWithoutARequest(t *testing.T) {
	r := &route{reply: func(*http.Request) (int, string) {
		t.Fatal("a link that already names a work needs no request")
		return 500, ""
	}}
	expander := newTestExpander(t, r)
	expanded, err := expander.Expand(context.Background(), "https://www.kuaishou.com/short-video/3xabc123")
	if err != nil {
		t.Fatalf("expand: %v", err)
	}
	if expanded != "https://www.kuaishou.com/short-video/3xabc123" {
		t.Fatalf("unexpected canonical link: %q", expanded)
	}
	if len(r.seen) != 0 {
		t.Fatalf("no request expected: %v", r.seen)
	}
}

func TestExpandFollowsAShareLink(t *testing.T) {
	r := &route{reply: func(request *http.Request) (int, string) {
		if request.URL.Host != "v.kuaishou.com" {
			t.Fatalf("unexpected host %s", request.URL.Host)
		}
		return 200, `<html><a href="https://www.kuaishou.com/short-video/3xresolved">看作品</a></html>`
	}}
	expander := newTestExpander(t, r)
	expanded, err := expander.Expand(context.Background(), "https://v.kuaishou.com/AbCdEf")
	if err != nil {
		t.Fatalf("expand: %v", err)
	}
	if !strings.HasSuffix(expanded, "/short-video/3xresolved") {
		t.Fatalf("share link not resolved: %q", expanded)
	}
	if len(r.seen) != 1 {
		t.Fatalf("one request expected: %v", r.seen)
	}
}

// TestExpandKeepsTheAuthorEID covers the round trip the parse worker makes:
// expand what the user pasted, then resolve it again. Flattening a live work link
// into a bare /short-video/<id> one here would drop the eid the live endpoint
// needs for an image set, and nothing downstream could recover it.
func TestExpandKeepsTheAuthorEID(t *testing.T) {
	r := &route{reply: func(*http.Request) (int, string) {
		t.Fatal("a link that already names the work needs no request")
		return 500, ""
	}}
	expander := newTestExpander(t, r)
	expanded, err := expander.Expand(context.Background(), "https://live.kuaishou.com/u/3xgqbnzwbmekmqm/3x5sis96ki85stk")
	if err != nil {
		t.Fatalf("expand: %v", err)
	}
	ref, err := kuaishou.ParseWorkInput(expanded)
	if err != nil || !ref.Resolved() {
		t.Fatalf("the expanded link must parse again: %q", expanded)
	}
	if ref.ID != "3x5sis96ki85stk" || ref.EID != "3xgqbnzwbmekmqm" {
		t.Fatalf("the author eid was dropped: %+v", ref)
	}
}

func TestExpandRejectsInputWithoutAWork(t *testing.T) {
	r := &route{reply: func(*http.Request) (int, string) {
		t.Fatal("parsing must not touch the network")
		return 500, ""
	}}
	expander := newTestExpander(t, r)
	if _, err := expander.Expand(context.Background(), "https://www.kuaishou.com/profile/3xau222"); err == nil {
		t.Fatal("an author page is not a work link")
	}
}

func TestUserFetcherPagesWorksByAuthor(t *testing.T) {
	r := &route{reply: func(request *http.Request) (int, string) {
		if !strings.HasSuffix(request.URL.Path, "/rest/v/profile/feed") {
			t.Fatalf("unexpected path %s", request.URL.Path)
		}
		return 200, profileFeed
	}}
	fetcher := UserFetcher{Sessions: newTestSessions(t, r)}
	page, err := fetcher.FetchUserPage(context.Background(), "account", site.Kuaishou, xhsapi.UserRef{ID: "3xau222"}, "")
	if err != nil {
		t.Fatalf("fetch page: %v", err)
	}
	if page.Cursor != "next" || !page.HasMore || page.CredentialVersion != 1 {
		t.Fatalf("paging lost: %+v", page)
	}
	if len(page.Notes) != 2 {
		t.Fatalf("works lost: %+v", page.Notes)
	}
	first := page.Notes[0]
	if first.Ref.ID != "3xaaa111" || first.Title != "第一个作品" || first.RawKind != "video" {
		t.Fatalf("unexpected first note: %+v", first)
	}
	// The listing is addressed by the author's eid, so the references have to
	// carry it: an image set cannot be fetched later without it.
	if first.Ref.EID != "3xau222" {
		t.Fatalf("the author eid must travel with the work: %+v", first.Ref)
	}
	if first.PublishedAtMS == nil || *first.PublishedAtMS != 1700000000000 {
		t.Fatalf("published time lost: %+v", first.PublishedAtMS)
	}
	if page.Notes[1].Ref.ID != "3xbbb222" {
		t.Fatalf("second note lost: %+v", page.Notes[1])
	}
}

func TestUserFetcherReadsTheAuthorFromTheFirstWork(t *testing.T) {
	r := &route{reply: func(*http.Request) (int, string) { return 200, profileFeed }}
	fetcher := UserFetcher{Sessions: newTestSessions(t, r)}
	user, err := fetcher.FetchUser(context.Background(), "account", site.Kuaishou, "3xau222")
	if err != nil {
		t.Fatalf("fetch user: %v", err)
	}
	if user.Nickname != "作者名" || user.AvatarURL != "https://a/1.png" {
		t.Fatalf("identity not read from the listing: %+v", user)
	}
	if len(user.Raw) == 0 {
		t.Fatal("the profile snapshot must be stored")
	}
}

func TestUserFetcherReportsAMissingWWWSession(t *testing.T) {
	r := &route{reply: func(*http.Request) (int, string) {
		return 200, `{"result":109,"error_msg":"need login"}`
	}}
	fetcher := UserFetcher{Sessions: newTestSessions(t, r)}
	_, err := fetcher.FetchUserPage(context.Background(), "account", site.Kuaishou, xhsapi.UserRef{ID: "3xau222"}, "")
	var failure *notes.Failure
	if !errors.As(err, &failure) {
		t.Fatalf("want a typed failure, got %v", err)
	}
	if failure.Kind != notes.ErrorAccount || !strings.Contains(failure.Message, "www") {
		t.Fatalf("109 must name the missing session: %+v", failure)
	}
}

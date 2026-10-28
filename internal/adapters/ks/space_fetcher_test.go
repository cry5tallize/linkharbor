package ks

import (
	"context"
	"errors"
	"net/http"
	"testing"

	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/notes"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/userspace"
	"github.com/cry5tallize/xhs_spider_desktop/internal/xhsapi"
)

func newTestSpaceFetcher(t *testing.T, r *route) SpaceFetcher {
	t.Helper()
	return SpaceFetcher{Sessions: newTestSessions(t, r)}
}

func TestSpaceProfileComesFromTheFirstWork(t *testing.T) {
	r := &route{reply: func(*http.Request) (int, string) { return 200, profileFeed }}
	fetcher := newTestSpaceFetcher(t, r)
	profile, err := fetcher.Profile(context.Background(), site.Kuaishou, "account", 1, "3xau222")
	if err != nil {
		t.Fatalf("profile: %v", err)
	}
	if profile.Nickname != "作者名" || profile.AvatarURL != "https://a/1.png" {
		t.Fatalf("identity not read from the listing: %+v", profile)
	}
	if profile.ID != "3xau222" {
		t.Fatalf("author id lost: %q", profile.ID)
	}
	// The bio is not reported by this endpoint; leaving it empty is honest.
	if profile.Description != "" {
		t.Fatalf("nothing should be invented for the bio: %q", profile.Description)
	}
}

func TestSpaceProfileKeepsTheIdForAnEmptyAuthor(t *testing.T) {
	r := &route{reply: func(*http.Request) (int, string) { return 200, `{"result":1,"feeds":[]}` }}
	fetcher := newTestSpaceFetcher(t, r)
	profile, err := fetcher.Profile(context.Background(), site.Kuaishou, "account", 1, "3xau222")
	if err != nil {
		t.Fatalf("profile: %v", err)
	}
	if profile.ID != "3xau222" || profile.Nickname != "" {
		t.Fatalf("an author without works keeps only the id: %+v", profile)
	}
}

func TestSpaceFetchMapsWorksToCards(t *testing.T) {
	r := &route{reply: func(*http.Request) (int, string) { return 200, profileFeed }}
	fetcher := newTestSpaceFetcher(t, r)
	page, err := fetcher.Fetch(context.Background(), site.Kuaishou, "account", 1, xhsapi.UserRef{ID: "3xau222"}, userspace.Posted, "")
	if err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if page.Cursor != "next" || !page.HasMore {
		t.Fatalf("paging lost: %+v", page)
	}
	if len(page.Items) != 2 {
		t.Fatalf("works lost: %+v", page.Items)
	}
	card := page.Items[0].Card
	if card.ID != "3xaaa111" || card.Title != "第一个作品" || card.Kind != "video" {
		t.Fatalf("unexpected card: %+v", card)
	}
	if page.Items[0].Ref.ID != "3xaaa111" {
		t.Fatalf("the selection reference must carry the work id: %+v", page.Items[0].Ref)
	}
	// Every work in this page belongs to the author it was listed for, and the
	// selection is fetched later: an image set needs that eid.
	if page.Items[0].Ref.EID != "3xau222" {
		t.Fatalf("the selection reference must carry the author eid: %+v", page.Items[0].Ref)
	}
	if card.Likes != "12" {
		t.Fatalf("like count lost: %q", card.Likes)
	}
}

func TestSpaceFetchRejectsTheCollectedTab(t *testing.T) {
	r := &route{reply: func(*http.Request) (int, string) {
		t.Fatal("an unsupported tab must not cost a request")
		return 500, ""
	}}
	fetcher := newTestSpaceFetcher(t, r)
	_, err := fetcher.Fetch(context.Background(), site.Kuaishou, "account", 1, xhsapi.UserRef{ID: "3xau222"}, userspace.Collected, "")
	var failure *notes.Failure
	if !errors.As(err, &failure) || failure.Kind != notes.ErrorResponse {
		t.Fatalf("want a typed refusal, got %v", err)
	}
}

func TestSpaceProfileReportsAMissingWWWSession(t *testing.T) {
	r := &route{reply: func(*http.Request) (int, string) {
		return 200, `{"result":109,"error_msg":"need login"}`
	}}
	fetcher := newTestSpaceFetcher(t, r)
	_, err := fetcher.Profile(context.Background(), site.Kuaishou, "account", 1, "3xau222")
	var failure *notes.Failure
	if !errors.As(err, &failure) || failure.Kind != notes.ErrorAccount {
		t.Fatalf("109 must be an account problem: %v", err)
	}
}

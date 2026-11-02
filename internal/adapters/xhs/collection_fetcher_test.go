package xhs

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/notes"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/userspace"
	"github.com/cry5tallize/xhs_spider_desktop/internal/xhsapi"
)

func userPageFetchers(t *testing.T, data string) (UserFetcher, *CollectionFetcher) {
	t.Helper()
	s := NewSessions(context.Background(), &testCookies{version: 1, enabled: true})
	t.Cleanup(func() { s.Close() })
	transport := &userTransport{data: data}
	s.newClient = func(cookie string) (*xhsapi.Client, error) {
		return xhsapi.NewClient(cookie, xhsapi.Options{Transport: transport, DSL: "1790999998000", Clock: func() time.Time { return time.UnixMilli(1791000000000) }})
	}
	collection := NewCollectionFetcher(s)
	t.Cleanup(func() { collection.Close() })
	return UserFetcher{Sessions: s}, collection
}

func TestUserPageFetchersShareNormalizedEntries(t *testing.T) {
	const data = `{"notes":[{"note_id":"AAAAAAAAAAAAAAAAAAAAAAAA","display_title":"First","type":"normal","time":1791000000000,"xsec_token":"note-token","xsec_source":"pc_user","cover":{"url_default":"https://cdn.test/cover"},"user":{"nickname":"Author"}},` +
		`{"id":"bbbbbbbbbbbbbbbbbbbbbbbb","title":"Second","type":"video","time":null}],"has_more":true,"cursor":123,"total":"unknown"}`
	browser, batch := userPageFetchers(t, data)
	ctx := context.Background()
	ref := xhsapi.UserRef{ID: strings.Repeat("c", 24), Token: "author-token"}
	shown, err := browser.Fetch(ctx, site.XHS, "account", 1, ref, userspace.Posted, "")
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := batch.FetchUserPage(ctx, "account", site.XHS, ref, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(shown.Items) != 2 || len(parsed.Notes) != 2 || !shown.HasMore || !parsed.HasMore || shown.Cursor != "123" || parsed.Cursor != shown.Cursor || parsed.CredentialVersion != 1 {
		t.Fatalf("pagination or provenance changed: shown=%+v, parsed=%+v", shown, parsed)
	}
	for i, entry := range shown.Items {
		got := parsed.Notes[i]
		if got.Ref != entry.Ref || got.Title != entry.Card.Title || got.RawKind != entry.Card.Kind || !reflect.DeepEqual(got.PublishedAtMS, entry.PublishedAtMS) {
			t.Fatalf("entry %d diverged between browsing and parsing", i)
		}
	}
	first := parsed.Notes[0]
	if first.Ref.ID != strings.Repeat("a", 24) || first.Ref.Token != "note-token" || first.PublishedAtMS == nil || *first.PublishedAtMS != 1791000000000 {
		t.Fatalf("access parameters or publication time lost: %+v", first)
	}
	if parsed.Notes[1].Title != "Second" || parsed.Notes[1].Ref.Source != "pc_user" || parsed.Notes[1].PublishedAtMS != nil {
		t.Fatalf("fallback fields changed: %+v", parsed.Notes[1])
	}
	if shown.Items[0].Card.CoverURL != "https://cdn.test/cover" || shown.Items[0].Card.AuthorName != "Author" || len(shown.Warnings) != 1 || shown.Total != nil {
		t.Fatalf("summary or nonfatal total warning changed: %+v", shown)
	}
}

func TestUserPageFetchersKeepDifferentInvalidEntryPolicies(t *testing.T) {
	const valid = `{"note_id":"aaaaaaaaaaaaaaaaaaaaaaaa","title":"Good","type":"video"}`
	for _, tc := range []struct {
		name, bad  string
		usableTime bool
	}{
		{"malformed entry", `42`, false},
		{"missing ID", `{"title":"Missing"}`, false},
		{"invalid ID", `{"note_id":"not-a-note"}`, false},
		{"long token", `{"note_id":"bbbbbbbbbbbbbbbbbbbbbbbb","xsec_token":"` + strings.Repeat("t", 4097) + `"}`, false},
		{"long source", `{"note_id":"bbbbbbbbbbbbbbbbbbbbbbbb","xsec_source":"` + strings.Repeat("s", 129) + `"}`, false},
		{"malformed time", `{"note_id":"bbbbbbbbbbbbbbbbbbbbbbbb","time":"unknown"}`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := fmt.Sprintf(`{"notes":[%s,%s],"has_more":false}`, valid, tc.bad)
			browser, batch := userPageFetchers(t, data)
			ctx := context.Background()
			ref := xhsapi.UserRef{ID: strings.Repeat("c", 24)}
			shown, err := browser.Fetch(ctx, site.XHS, "account", 1, ref, userspace.Posted, "")
			if err != nil {
				t.Fatal(err)
			}
			if tc.usableTime {
				if len(shown.Items) != 2 || shown.Items[1].PublishedAtMS != nil || len(shown.Warnings) != 0 {
					t.Fatal("optional malformed time hid a usable browsing entry")
				}
			} else if len(shown.Items) != 1 || len(shown.Warnings) != 1 {
				t.Fatalf("browsing must retain the good entry and warn: %+v", shown)
			}
			parsed, err := batch.FetchUserPage(ctx, "account", site.XHS, ref, "")
			var failure *notes.Failure
			if !errors.As(err, &failure) || failure.Kind != notes.ErrorResponse || !strings.Contains(failure.Message, "第2条") || len(parsed.Notes) != 0 {
				t.Fatalf("batch must reject the incomplete page: %+v, %v", parsed, err)
			}
		})
	}
}

func TestUserPageFetchersRejectInvalidPages(t *testing.T) {
	for _, data := range []string{
		`{"notes":[],"has_more":false,"is_private":true}`,
		`{"notes":null,"has_more":false}`,
		`{"notes":[]}`,
		`{"notes":[],"has_more":true,"cursor":"next"}`,
		`{"notes":[{"note_id":"aaaaaaaaaaaaaaaaaaaaaaaa"}],"has_more":true}`,
		`{"notes":[],"has_more":false,"cursor":{}}`,
	} {
		browser, batch := userPageFetchers(t, data)
		ctx := context.Background()
		ref := xhsapi.UserRef{ID: strings.Repeat("c", 24)}
		_, browseErr := browser.Fetch(ctx, site.XHS, "account", 1, ref, userspace.Posted, "")
		_, parseErr := batch.FetchUserPage(ctx, "account", site.XHS, ref, "")
		var failure *notes.Failure
		if browseErr == nil || !errors.As(parseErr, &failure) || failure.Kind != notes.ErrorResponse {
			t.Fatalf("invalid page accepted: %s; browsing=%v, batch=%v", data, browseErr, parseErr)
		}
	}
}

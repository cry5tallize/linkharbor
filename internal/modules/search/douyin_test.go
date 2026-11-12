package search

import (
	"context"
	"errors"
	"testing"

	"github.com/cry5tallize/linkharbor/internal/content"
	"github.com/cry5tallize/linkharbor/internal/modules/accounts"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
)

type dyAccounts struct{ version int64 }

func (a *dyAccounts) SessionAccount(context.Context, string) (accounts.Account, error) {
	return accounts.Account{Platform: site.Douyin, Enabled: true, HasCookie: true, CredentialVersion: a.version, Status: accounts.Valid}, nil
}

type dyPages struct {
	calls []FetchOptions
	fail  bool
}

func (f *dyPages) SearchID(context.Context, string, int64) (string, error) { return "", nil }
func (f *dyPages) Fetch(_ context.Context, _ string, _ int64, _ string, o FetchOptions) (content.SearchNotesPage, error) {
	f.calls = append(f.calls, o)
	if f.fail {
		f.fail = false
		return content.SearchNotesPage{}, errors.New("retry page")
	}
	id := "7433523124836060411"
	cursor := "31"
	if o.Page == 2 {
		id = "7433523124836060412"
		cursor = "70"
	}
	return content.SearchNotesPage{Items: []content.SearchEntry{{Card: content.SearchCard{ID: id}, Ref: content.NoteRef{ID: id}}}, NextCursor: cursor, SearchID: "returned-search-id", HasMore: true}, nil
}
func TestDouyinSearchOwnsCursorAndPlatform(t *testing.T) {
	a := &dyAccounts{version: 1}
	f := &dyPages{}
	s := NewService(a, f)
	defer s.Close()
	ctx := context.Background()
	first, e := s.Start(ctx, Input{RequestID: "dy-search", AccountID: "dy-account", Keyword: "test"})
	if e != nil || first.Platform != site.Douyin {
		t.Fatal(first, e)
	}
	f.fail = true
	if _, e = s.Next(ctx, PageInput{SessionID: first.SessionID, Page: 2}); e == nil {
		t.Fatal("failure hidden")
	}
	second, e := s.Next(ctx, PageInput{SessionID: first.SessionID, Page: 2})
	if e != nil {
		t.Fatal(e)
	}
	if len(f.calls) != 3 || f.calls[0].Cursor != "" || f.calls[1].Cursor != "31" || f.calls[2].Cursor != "31" || f.calls[2].SearchID != "returned-search-id" {
		t.Fatalf("cursor advanced on failure: %+v", f.calls)
	}
	platform, account, version, refs, e := s.Resolve(ctx, Selection{SessionID: second.SessionID, RequestID: "prepare", NoteIDs: []string{second.Items[0].ID}})
	if e != nil || platform != site.Douyin || account != "dy-account" || version != 1 || len(refs) != 1 {
		t.Fatal(platform, account, version, refs, e)
	}
	if _, e = s.Next(ctx, PageInput{SessionID: first.SessionID, Page: 3}); e == nil {
		t.Fatal("repeated remote cursor accepted")
	}
	a.version = 2
	if _, _, _, _, e = s.Resolve(ctx, Selection{SessionID: first.SessionID, RequestID: "prepare", NoteIDs: []string{first.Items[0].ID}}); e == nil {
		t.Fatal("old credential selection accepted")
	}
}

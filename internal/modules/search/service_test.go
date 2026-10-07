package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/accounts"
	"github.com/cry5tallize/xhs_spider_desktop/internal/xhsapi"
)

type fakeAccounts struct {
	version  int64
	disabled bool
}

func (a *fakeAccounts) SessionAccount(context.Context, string) (accounts.Account, error) {
	return accounts.Account{Enabled: !a.disabled, HasCookie: true, CredentialVersion: a.version, Status: accounts.Valid}, nil
}

type fakeFetcher struct {
	calls  []xhsapi.SearchNotesOptions
	fail   bool
	cancel bool
}

func (f *fakeFetcher) SearchID(context.Context, string, int64) (string, error) {
	return "remote-search", nil
}
func (f *fakeFetcher) Fetch(ctx context.Context, _ string, _ int64, _ string, o xhsapi.SearchNotesOptions) (xhsapi.SearchNotesPage, error) {
	f.calls = append(f.calls, o)
	if f.fail {
		f.fail = false
		return xhsapi.SearchNotesPage{}, errors.New("temporary failure")
	}
	if f.cancel {
		return xhsapi.SearchNotesPage{}, context.Canceled
	}
	cards := []xhsapi.SearchEntry{}
	if o.Page > 1 {
		cards = append(cards, xhsapi.SearchEntry{Card: xhsapi.SearchCard{ID: "aaaaaaaaaaaaaaaaaaaaaaaa"}, Ref: xhsapi.NoteRef{ID: "aaaaaaaaaaaaaaaaaaaaaaaa", Token: "stronger-token"}})
	}
	id := fmt.Sprintf("%024x", o.Page)
	if o.Page == 1 {
		id = "aaaaaaaaaaaaaaaaaaaaaaaa"
	}
	cards = append(cards, xhsapi.SearchEntry{Card: xhsapi.SearchCard{ID: id, Title: "search summary"}, Ref: xhsapi.NoteRef{ID: id, Token: "secret-token", Source: "pc_search"}})
	return xhsapi.SearchNotesPage{Items: cards, HasMore: true}, ctx.Err()
}
func setup() (*Service, *fakeAccounts, *fakeFetcher) {
	a := &fakeAccounts{version: 1}
	f := &fakeFetcher{}
	return NewService(a, f), a, f
}
func input() Input {
	return Input{RequestID: "session", AccountID: "account", Keyword: " test ", Sort: string(xhsapi.SortLatest), Kind: 1, Time: 2}
}
func TestSearchSessionIdentityDedupAndSelection(t *testing.T) {
	s, _, f := setup()
	ctx := context.Background()
	first, err := s.Start(ctx, input())
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.Start(ctx, input())
	if err != nil || again.SessionID != first.SessionID || len(f.calls) != 1 {
		t.Fatal("first page not idempotent", err)
	}
	second, err := s.Next(ctx, PageInput{SessionID: first.SessionID, Page: 2})
	if err != nil || len(second.Items) != 1 {
		t.Fatal(second, err)
	}
	if f.calls[0].SearchID != f.calls[1].SearchID || f.calls[1].Page != 2 || f.calls[1].Sort != xhsapi.SortLatest || f.calls[1].NoteType != xhsapi.NoteVideo || f.calls[1].NoteTime != 2 {
		t.Fatal(f.calls)
	}
	account, version, refs, err := s.Resolve(ctx, Selection{SessionID: first.SessionID, NoteIDs: []string{first.Items[0].ID, first.Items[0].ID}, RequestID: "parse"})
	if err != nil || account != "account" || version != 1 || len(refs) != 1 || refs[0].Token != "secret-token" {
		t.Fatal(account, version, refs, err)
	}
	public, _ := json.Marshal(first)
	if strings.Contains(string(public), "secret-token") {
		t.Fatal("reference exposed")
	}
	if _, _, _, err := s.Resolve(ctx, Selection{SessionID: first.SessionID, NoteIDs: []string{"other"}, RequestID: "parse"}); err == nil {
		t.Fatal("foreign selection accepted")
	}
}
func TestSearchFailedPagesAndChangedCredentials(t *testing.T) {
	s, a, f := setup()
	ctx := context.Background()
	f.fail = true
	if _, err := s.Start(ctx, input()); err == nil {
		t.Fatal("failure hidden")
	}
	page, err := s.Start(ctx, input())
	if err != nil {
		t.Fatal(err)
	}
	if f.calls[0].SearchID != f.calls[1].SearchID {
		t.Fatal("retry changed identity")
	}
	if _, err := s.Next(ctx, PageInput{SessionID: page.SessionID, Page: 3}); err == nil {
		t.Fatal("out of order accepted")
	}
	a.version = 2
	if _, err := s.Next(ctx, PageInput{SessionID: page.SessionID, Page: 2}); err == nil {
		t.Fatal("changed credential accepted")
	}
	if _, _, _, err := s.Resolve(ctx, Selection{SessionID: page.SessionID, NoteIDs: []string{page.Items[0].ID}, RequestID: "parse"}); err == nil {
		t.Fatal("changed account selected")
	}
}
func TestSearchSessionExpiryAndPageLimit(t *testing.T) {
	s, _, _ := setup()
	ctx := context.Background()
	page, err := s.Start(ctx, input())
	if err != nil {
		t.Fatal(err)
	}
	for number := 2; number <= 50; number++ {
		page, err = s.Next(ctx, PageInput{SessionID: page.SessionID, Page: number})
		if err != nil {
			t.Fatal(err)
		}
	}
	if page.HasMore || page.LimitReason == "" {
		t.Fatal("unbounded search")
	}
	s.clock = func() time.Time { return time.Now().Add(31 * time.Minute) }
	if _, err := s.Next(ctx, PageInput{SessionID: page.SessionID, Page: 1}); !errors.Is(err, ErrExpired) {
		t.Fatal(err)
	}
}
func TestInvalidSearchDoesNotCallRemote(t *testing.T) {
	s, _, f := setup()
	invalid := input()
	invalid.Keyword = " "
	if _, err := s.Start(context.Background(), invalid); err == nil || len(f.calls) > 0 {
		t.Fatal("invalid search was executed")
	}
}
func TestCanceledPageDoesNotAdvanceAndSessionCacheIsBounded(t *testing.T) {
	s, _, f := setup()
	now := time.Now()
	s.clock = func() time.Time { now = now.Add(time.Millisecond); return now }
	ctx := context.Background()
	page, err := s.Start(ctx, input())
	if err != nil {
		t.Fatal(err)
	}
	f.cancel = true
	if _, err = s.Next(ctx, PageInput{SessionID: page.SessionID, Page: 2}); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	f.cancel = false
	if page, err = s.Next(ctx, PageInput{SessionID: page.SessionID, Page: 2}); err != nil || len(page.Items) != 1 {
		t.Fatal(page, err)
	}
	for index := 0; index < 10; index++ {
		next := input()
		next.RequestID = fmt.Sprint(index)
		if _, err = s.Start(ctx, next); err != nil {
			t.Fatal(err)
		}
	}
	if len(s.sessions) != 8 {
		t.Fatal("session cache exceeded limit", len(s.sessions))
	}
	if _, err = s.Next(ctx, PageInput{SessionID: "session", Page: 1}); !errors.Is(err, ErrExpired) {
		t.Fatal("old session was not evicted", err)
	}
}

package search

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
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
func setup(t *testing.T) (*Service, *fakeAccounts, *fakeFetcher) {
	a := &fakeAccounts{version: 1}
	f := &fakeFetcher{}
	s := NewService(a, f)
	t.Cleanup(func() { s.Close() })
	return s, a, f
}
func input() Input {
	return Input{RequestID: "session", AccountID: "account", Keyword: " test ", Sort: string(xhsapi.SortLatest), Kind: 1, Time: 2}
}
func TestSearchSessionIdentityDedupAndSelection(t *testing.T) {
	s, _, f := setup(t)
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
	s, a, f := setup(t)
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
	s, _, _ := setup(t)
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
	s, _, f := setup(t)
	invalid := input()
	invalid.Keyword = " "
	if _, err := s.Start(context.Background(), invalid); err == nil || len(f.calls) > 0 {
		t.Fatal("invalid search was executed")
	}
}
func TestCanceledPageDoesNotAdvanceAndSessionCacheIsBounded(t *testing.T) {
	s, _, f := setup(t)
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
	if s.sessions.Len() != 8 {
		t.Fatal("session cache exceeded limit", s.sessions.Len())
	}
	if _, err = s.Next(ctx, PageInput{SessionID: sessionKey(Input{RequestID: "session", AccountID: "account", Keyword: "test", Sort: string(xhsapi.SortLatest), Kind: 1, Time: 2}, 1), Page: 1}); !errors.Is(err, ErrExpired) {
		t.Fatal("old session was not evicted", err)
	}
}
func TestCacheKeysIsolationFixedExpiryAndMetrics(t *testing.T) {
	s, _, f := setup(t)
	ctx := context.Background()
	now := time.Now()
	s.clock = func() time.Time { return now }
	first, err := s.Start(ctx, input())
	if err != nil {
		t.Fatal(err)
	}
	if first.CacheHit || first.ExpiresAtMS-first.FetchedAtMS != 30*time.Minute.Milliseconds() {
		t.Fatal(first)
	}
	now = now.Add(10 * time.Minute)
	cached, err := s.Next(ctx, PageInput{SessionID: first.SessionID, Page: 1})
	if err != nil || !cached.CacheHit || cached.ExpiresAtMS != first.ExpiresAtMS || len(f.calls) != 1 {
		t.Fatal(cached, err)
	}
	next, err := s.Next(ctx, PageInput{SessionID: first.SessionID, Page: 2})
	if err != nil || next.ExpiresAtMS != first.ExpiresAtMS {
		t.Fatal(next, err)
	}
	stats := s.Stats()
	if stats.Pages.Hits != 1 || stats.Pages.Misses != 2 || stats.Pages.Size != 2 || stats.RemoteRequests != 2 || stats.Algorithm != "FIFO" {
		t.Fatal(stats)
	}
	for _, patch := range []Input{{AccountID: "other"}, {Sort: "general"}, {Keyword: "TEST"}, {Kind: 2}, {Time: 3}, {Range: 1}, {RequestID: "another"}} {
		other := input()
		other.Keyword = "test"
		if patch.AccountID != "" {
			other.AccountID = patch.AccountID
		}
		if patch.Sort != "" {
			other.Sort = patch.Sort
		}
		if patch.Keyword != "" {
			other.Keyword = patch.Keyword
		}
		if patch.Kind != 0 {
			other.Kind = patch.Kind
		}
		if patch.Time != 0 {
			other.Time = patch.Time
		}
		if patch.Range != 0 {
			other.Range = patch.Range
		}
		if patch.RequestID != "" {
			other.RequestID = patch.RequestID
		}
		if sessionKey(other, 1) == first.SessionID {
			t.Fatal("cache key collision", other)
		}
	}
	now = now.Add(21 * time.Minute)
	if _, err = s.Next(ctx, PageInput{SessionID: first.SessionID, Page: 1}); !errors.Is(err, ErrExpired) {
		t.Fatal(err)
	}
	if s.pages.Len() != 0 || s.Stats().Expirations != 1 {
		t.Fatal(s.Stats())
	}
}
func TestFIFOReadsDoNotKeepSessionAndEvictionClearsPages(t *testing.T) {
	a := &fakeAccounts{version: 1}
	f := &fakeFetcher{}
	s := newService(a, f, time.Minute, 2)
	defer s.Close()
	ctx := context.Background()
	first, err := s.Start(ctx, input())
	if err != nil {
		t.Fatal(err)
	}
	secondInput := input()
	secondInput.RequestID = "second"
	second, err := s.Start(ctx, secondInput)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Next(ctx, PageInput{SessionID: first.SessionID, Page: 1}); err != nil {
		t.Fatal(err)
	}
	thirdInput := input()
	thirdInput.RequestID = "third"
	if _, err = s.Start(ctx, thirdInput); err != nil {
		t.Fatal(err)
	}
	if _, err = s.Next(ctx, PageInput{SessionID: first.SessionID, Page: 1}); !errors.Is(err, ErrExpired) {
		t.Fatal("FIFO read refreshed insertion", err)
	}
	if s.pages.Has(pageKey(first.SessionID, 1)) {
		t.Fatal("orphan page survived session eviction")
	}
	if _, err = s.Next(ctx, PageInput{SessionID: second.SessionID, Page: 1}); err != nil {
		t.Fatal(err)
	}
	if s.Stats().CapacityEvictions != 1 || s.Stats().Pages.Size != 2 {
		t.Fatal(s.Stats())
	}
}
func TestCachexTTLExpiresWithoutNetworkRefetch(t *testing.T) {
	a := &fakeAccounts{version: 1}
	f := &fakeFetcher{}
	s := newService(a, f, 20*time.Millisecond, 2)
	defer s.Close()
	page, err := s.Start(context.Background(), input())
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(35 * time.Millisecond)
	if _, err = s.Next(context.Background(), PageInput{SessionID: page.SessionID, Page: 1}); !errors.Is(err, ErrExpired) {
		t.Fatal(err)
	}
	if len(f.calls) != 1 || s.pages.Has(pageKey(page.SessionID, 1)) {
		t.Fatal("expired page refetched")
	}
}
func TestConcurrentPageRequestsShareFetchAndCachedSnapshot(t *testing.T) {
	s, _, f := setup(t)
	ctx := context.Background()
	first, err := s.Start(ctx, input())
	if err != nil {
		t.Fatal(err)
	}
	var group sync.WaitGroup
	results := make(chan Page, 8)
	failures := make(chan error, 8)
	for count := 0; count < 8; count++ {
		group.Add(1)
		go func() {
			defer group.Done()
			page, err := s.Next(ctx, PageInput{SessionID: first.SessionID, Page: 2})
			if err != nil {
				failures <- err
				return
			}
			results <- page
		}()
	}
	group.Wait()
	close(results)
	close(failures)
	for err := range failures {
		t.Fatal(err)
	}
	hits := 0
	for page := range results {
		if page.Page != 2 || len(page.Items) != 1 {
			t.Fatal(page)
		}
		if page.CacheHit {
			hits++
		}
	}
	if len(f.calls) != 2 || hits != 7 {
		t.Fatal("duplicate page fetch", len(f.calls), hits)
	}
}

package userspace

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/cry5tallize/linkharbor/internal/modules/accounts"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
	xhssdk "github.com/cry5tallize/linkharbor/internal/platform/xhs"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

type fakeAccount struct{ version atomic.Int64 }

func (a *fakeAccount) SessionAccount(context.Context, string) (accounts.Account, error) {
	return accounts.Account{Platform: site.XHS, Enabled: true, HasCookie: true, Status: accounts.Valid, CredentialVersion: a.version.Load()}, nil
}

type fakeFetcher struct {
	mu       sync.Mutex
	calls    []string
	profiles int
	fail     bool
	repeated bool
	block    chan struct{}
	started  chan struct{}
	amount   int
}

func (f *fakeFetcher) ResolveUser(input string) (site.Platform, xhssdk.UserRef, error) {
	platform, id, ok := site.AuthorRef(input)
	if !ok {
		return site.Unknown, xhssdk.UserRef{}, errors.New("invalid author")
	}
	if platform == site.Kuaishou {
		return platform, xhssdk.UserRef{ID: id}, nil
	}
	ref, err := xhssdk.ParseUserURL(input)
	return platform, ref, err
}

func (f *fakeFetcher) Profile(_ context.Context, _ site.Platform, _ string, _ int64, id string) (xhssdk.UserProfile, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.profiles++
	return xhssdk.UserProfile{ID: id, Nickname: "Author"}, nil
}
func (f *fakeFetcher) Fetch(ctx context.Context, _ site.Platform, _ string, _ int64, _ xhssdk.UserRef, kind Kind, cursor string) (xhssdk.UserNotesPage, error) {
	f.mu.Lock()
	f.calls = append(f.calls, kind.String()+":"+cursor)
	fail := f.fail
	f.fail = false
	repeat := f.repeated
	block, started := f.block, f.started
	f.mu.Unlock()
	if started != nil {
		select {
		case started <- struct{}{}:
		default:
		}
	}
	if block != nil {
		select {
		case <-block:
		case <-ctx.Done():
			return xhssdk.UserNotesPage{}, ctx.Err()
		}
	}
	if fail {
		return xhssdk.UserNotesPage{}, errors.New("temporary network failure")
	}
	next := "c1"
	id := "aaaaaaaaaaaaaaaaaaaaaaaa"
	if cursor != "" {
		next = "c2"
		id = "bbbbbbbbbbbbbbbbbbbbbbbb"
	}
	if repeat {
		next = cursor
	}
	items := []xhssdk.SearchEntry{{Card: xhssdk.SearchCard{ID: id, Title: kind.String()}, Ref: xhssdk.NoteRef{ID: id, Token: "private-token", Source: "pc_user"}}}
	if f.amount > 0 {
		items = nil
		for n := 0; n < f.amount; n++ {
			id := fmt.Sprintf("%024x", n+1)
			items = append(items, xhssdk.SearchEntry{Card: xhssdk.SearchCard{ID: id}, Ref: xhssdk.NoteRef{ID: id}})
		}
	}
	return xhssdk.UserNotesPage{Items: items, HasMore: true, Cursor: next}, nil
}
func TestResponseSizeIsIndependentOfRequestedSize(t *testing.T) {
	for _, count := range []int{1, 29, 30, 31, 60, 200, 201} {
		t.Run(fmt.Sprint(count), func(t *testing.T) {
			s, _, f := setup(t)
			f.amount = count
			p, err := s.Start(context.Background(), input())
			if count > 200 {
				if err == nil {
					t.Fatal("oversized response accepted")
				}
			} else if err != nil || len(p.Items) != count {
				t.Fatal(count, p, err)
			}
		})
	}
}
func setup(t *testing.T) (*Service, *fakeAccount, *fakeFetcher) {
	a := &fakeAccount{}
	a.version.Store(1)
	f := &fakeFetcher{}
	s := NewService(a, f)
	t.Cleanup(func() { s.Close() })
	return s, a, f
}
func input() Input {
	return Input{AccountID: "account", CredentialVersion: 1, RequestID: "request", UserURL: "cccccccccccccccccccccccc", Kind: Posted}
}

// TestKuaishouPageNeedsAKuaishouAccount pins the account/platform pairing: the
// access account is a 小红书 one here, so a Kuaishou author must be refused before
// any request is made.
func TestKuaishouPageNeedsAKuaishouAccount(t *testing.T) {
	s, _, f := setup(t)
	ctx := context.Background()
	_, err := s.Start(ctx, Input{
		AccountID:         "account",
		CredentialVersion: 1,
		RequestID:         "kuaishou",
		UserURL:           "https://www.kuaishou.com/profile/3xgqbnzwbmekmqm",
		Kind:              Posted,
	})
	if err == nil || !strings.Contains(err.Error(), "其他平台") {
		t.Fatalf("want a platform mismatch, got %v", err)
	}
	if len(f.calls) != 0 || f.profiles != 0 {
		t.Fatalf("the refusal must not cost a request: %v %d", f.calls, f.profiles)
	}
}
func TestUserCursorCacheAndTrustedSelection(t *testing.T) {
	s, _, f := setup(t)
	ctx := context.Background()
	first, err := s.Start(ctx, input())
	if err != nil {
		t.Fatal(err)
	}
	again, err := s.Start(ctx, input())
	if err != nil || !again.CacheHit || len(f.calls) != 1 {
		t.Fatal(again, err)
	}
	second, err := s.Next(ctx, PageInput{SessionID: first.SessionID, Page: 2})
	if err != nil || second.Items[0].ID == first.Items[0].ID || f.calls[1] != "posted:c1" {
		t.Fatal(second, err, f.calls)
	}
	back, err := s.Next(ctx, PageInput{SessionID: first.SessionID, Page: 1})
	if err != nil || !back.CacheHit || len(f.calls) != 2 {
		t.Fatal(back, err)
	}
	back.Items[0].Title = "mutated"
	back, err = s.Next(ctx, PageInput{SessionID: first.SessionID, Page: 1})
	if err != nil || back.Items[0].Title == "mutated" {
		t.Fatal("cache aliased", err)
	}
	platform, account, version, refs, err := s.Resolve(ctx, Selection{SessionID: first.SessionID, NoteIDs: []string{first.Items[0].ID, second.Items[0].ID}, RequestID: "prepare"})
	if err != nil || platform != site.XHS || account != "account" || version != 1 || len(refs) != 2 {
		t.Fatal(platform, account, version, refs, err)
	}
	raw, _ := json.Marshal(second)
	var dto map[string]json.RawMessage
	if err = json.Unmarshal(raw, &dto); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "private-token") || dto["cursor"] != nil {
		t.Fatal("private access context exposed")
	}
	if _, _, _, _, err = s.Resolve(ctx, Selection{SessionID: first.SessionID, NoteIDs: []string{"foreign"}, RequestID: "prepare"}); err == nil {
		t.Fatal("foreign selection accepted")
	}
	before := s.Stats()
	_ = s.Stats()
	after := s.Stats()
	if before.Pages != after.Pages || before.Sessions != after.Sessions {
		t.Fatal("metrics lookup changes counters")
	}
}
func TestUserKeysIsolationAndFailedCursorRetry(t *testing.T) {
	s, a, f := setup(t)
	ctx := context.Background()
	base := input()
	first, err := s.Start(ctx, base)
	if err != nil {
		t.Fatal(err)
	}
	for _, other := range []Input{
		{AccountID: "other", RequestID: base.RequestID, UserURL: base.UserURL, Kind: base.Kind},
		{AccountID: base.AccountID, RequestID: base.RequestID, UserURL: base.UserURL, Kind: Collected},
		{AccountID: base.AccountID, RequestID: "refresh", UserURL: base.UserURL, Kind: base.Kind},
		{AccountID: base.AccountID, RequestID: base.RequestID, UserURL: "dddddddddddddddddddddddd", Kind: base.Kind},
		{AccountID: base.AccountID, RequestID: base.RequestID, UserURL: "https://www.xiaohongshu.com/user/profile/" + base.UserURL + "?xsec_token=private", Kind: base.Kind},
	} {
		p, e := s.Start(ctx, other)
		if e != nil || p.SessionID == first.SessionID {
			t.Fatal("key isolation", p, e)
		}
	}
	f.fail = true
	if _, err = s.Next(ctx, PageInput{SessionID: first.SessionID, Page: 2}); err == nil {
		t.Fatal("failure hidden")
	}
	if _, err = s.Next(ctx, PageInput{SessionID: first.SessionID, Page: 2}); err != nil {
		t.Fatal(err)
	}
	if f.calls[len(f.calls)-1] != f.calls[len(f.calls)-2] {
		t.Fatal("failed cursor advanced")
	}
	f.repeated = true
	if _, err = s.Next(ctx, PageInput{SessionID: first.SessionID, Page: 3}); err == nil {
		t.Fatal("repeated cursor accepted")
	}
	a.version.Store(2)
	beforeCalls := len(f.calls)
	if _, err = s.Start(ctx, input()); err == nil || len(f.calls) != beforeCalls {
		t.Fatal("credential rotation before start made a request")
	}
	if _, err = s.Next(ctx, PageInput{SessionID: first.SessionID, Page: 1}); err == nil {
		t.Fatal("credential change ignored")
	}
	if s.pages.Has(pageKey(first.SessionID, 1)) {
		t.Fatal("invalidated pages retained")
	}
}
func TestUserFIFOFixedDeadlineAndProfiles(t *testing.T) {
	s, _, f := setup(t)
	ctx := context.Background()
	now := time.Now()
	s.clock = func() time.Time { return now }
	first, err := s.Start(ctx, input())
	if err != nil {
		t.Fatal(err)
	}
	now = now.Add(10 * time.Minute)
	second, err := s.Next(ctx, PageInput{SessionID: first.SessionID, Page: 2})
	if err != nil || second.ExpiresAtMS != first.ExpiresAtMS {
		t.Fatal("sliding ttl", second, err)
	}
	for i := 0; i < 7; i++ {
		next := input()
		next.RequestID = fmt.Sprint(i)
		if _, err = s.Start(ctx, next); err != nil {
			t.Fatal(err)
		}
	}
	if _, err = s.Next(ctx, PageInput{SessionID: first.SessionID, Page: 1}); err != nil {
		t.Fatal(err)
	}
	next := input()
	next.RequestID = "last"
	if _, err = s.Start(ctx, next); err != nil {
		t.Fatal(err)
	}
	if s.pages.Has(pageKey(first.SessionID, 1)) || s.pages.Has(pageKey(first.SessionID, 2)) || s.Stats().CapacityEvictions != 1 {
		t.Fatal("FIFO/cleanup failed", s.Stats())
	}
	if _, err = s.Next(ctx, PageInput{SessionID: first.SessionID, Page: 1}); !errors.Is(err, ErrExpired) {
		t.Fatal(err)
	}
	profile, err := s.Profile(ctx, ProfileInput{AccountID: "account", UserURL: input().UserURL})
	if err != nil {
		t.Fatal(err)
	}
	cached, err := s.Profile(ctx, ProfileInput{AccountID: "account", UserURL: input().UserURL})
	if err != nil || !cached.CacheHit || cached.ExpiresAtMS != profile.ExpiresAtMS || f.profiles != 1 {
		t.Fatal(cached, err)
	}
	if _, err = s.Profile(ctx, ProfileInput{AccountID: "account", UserURL: input().UserURL, Refresh: true}); err != nil || f.profiles != 2 {
		t.Fatal(err)
	}
	now = now.Add(31 * time.Minute)
	if _, err = s.Next(ctx, PageInput{SessionID: listKey(next, site.XHS, xhssdk.UserRef{ID: next.UserURL, Source: "pc_search"}, 1), Page: 1}); !errors.Is(err, ErrExpired) {
		t.Fatal(err)
	}
}
func TestConcurrentUserPageAndCancelDoNotAdvance(t *testing.T) {
	s, _, f := setup(t)
	f.block = make(chan struct{})
	f.started = make(chan struct{}, 1)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { _, err := s.Start(ctx, input()); done <- err }()
	<-f.started
	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	f.mu.Lock()
	f.block = nil
	f.started = nil
	f.mu.Unlock()
	var wg sync.WaitGroup
	errs := make(chan error, 8)
	for i := 0; i < 8; i++ {
		wg.Go(func() { _, err := s.Start(context.Background(), input()); errs <- err })
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}
	if len(f.calls) != 2 {
		t.Fatal("concurrent duplicate fetch", f.calls)
	}
}

func TestEvictedInFlightPageCannotPopulateCache(t *testing.T) {
	a := &fakeAccount{}
	a.version.Store(1)
	f := &fakeFetcher{block: make(chan struct{}), started: make(chan struct{}, 1)}
	s := newService(a, f, time.Minute, 1)
	defer s.Close()
	done := make(chan error, 1)
	go func() { _, err := s.Start(context.Background(), input()); done <- err }()
	<-f.started
	f.mu.Lock()
	blocked := f.block
	f.block = nil
	f.started = nil
	f.mu.Unlock()
	next := input()
	next.RequestID = "new"
	newPage, err := s.Start(context.Background(), next)
	if err != nil {
		t.Fatal(err)
	}
	close(blocked)
	if err = <-done; !errors.Is(err, ErrExpired) {
		t.Fatal("old response accepted", err)
	}
	if s.pages.Len() != 1 || !s.pages.Has(pageKey(newPage.SessionID, 1)) {
		t.Fatal("old page leaked into cache", s.Stats())
	}
}
func TestNativeTTLAndInvalidInput(t *testing.T) {
	a := &fakeAccount{}
	a.version.Store(1)
	f := &fakeFetcher{}
	s := newService(a, f, 40*time.Millisecond, 2)
	defer s.Close()
	ctx := context.Background()
	for _, url := range []string{"bad", "https://www.xiaohongshu.com/explore/aaaaaaaaaaaaaaaaaaaaaaaa", "https://attacker.test/user/profile/aaaaaaaaaaaaaaaaaaaaaaaa"} {
		bad := input()
		bad.UserURL = url
		if _, err := s.Start(ctx, bad); err == nil {
			t.Fatal("invalid profile input accepted")
		}
	}
	if len(f.calls) != 0 {
		t.Fatal("invalid input made requests")
	}
	p, err := s.Start(ctx, input())
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(80 * time.Millisecond)
	if _, err = s.Next(ctx, PageInput{SessionID: p.SessionID, Page: 1}); !errors.Is(err, ErrExpired) {
		t.Fatal(err)
	}
	if s.pages.Len() != 0 || s.Stats().Expirations < 1 {
		t.Fatal("ttl cleanup", s.Stats())
	}
}

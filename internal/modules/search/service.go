package search

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"github.com/cry5tallize/linkharbor/internal/cachex"
	"github.com/cry5tallize/linkharbor/internal/content"
	"github.com/cry5tallize/linkharbor/internal/modules/accounts"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
)

const maxPages = 50
const maxNotes = 1000

var ErrExpired = errors.New("搜索会话已过期，请重新搜索")

type session struct {
	mu          sync.Mutex
	input       Input
	version     int64
	searchID    string
	platform    site.Platform
	cursor      string
	cursors     map[string]bool
	key         string
	loadedPages int
	hasMore     bool
	refs        map[string]content.NoteRef
	expires     time.Time
}
type Service struct {
	mu                sync.Mutex
	sessions          cachex.Cachex[string, *session]
	pages             cachex.Cachex[string, Page]
	accounts          AccountSource
	fetcher           Fetcher
	clock             func() time.Time
	ttl               time.Duration
	sessionCapacity   int
	capacityEvictions atomic.Int64
	expirations       atomic.Int64
	invalidations     atomic.Int64
	remoteRequests    atomic.Int64
	remoteFailures    atomic.Int64
	remoteDuration    atomic.Int64
	remoteCompleted   atomic.Int64
}

func NewService(accounts AccountSource, fetcher Fetcher) *Service {
	return newService(accounts, fetcher, 30*time.Minute, 8)
}
func newService(accounts AccountSource, fetcher Fetcher, ttl time.Duration, capacity int) *Service {
	s := &Service{accounts: accounts, fetcher: fetcher, clock: time.Now, ttl: ttl, sessionCapacity: capacity}
	s.pages = cachex.New(cachex.HotConfig[string, Page]{Algorithm: cachex.FIFO, Capacity: capacity * maxPages, TTL: ttl})
	s.sessions = cachex.New(cachex.HotConfig[string, *session]{Algorithm: cachex.FIFO, Capacity: capacity, TTL: ttl, OnEvict: func(key string, _ *session, reason cachex.EvictionReason) {
		switch reason {
		case cachex.EvictionReasonCapacity:
			s.capacityEvictions.Add(1)
		case cachex.EvictionReasonTTL:
			s.expirations.Add(1)
		case cachex.EvictionReasonManual:
			s.invalidations.Add(1)
		}
		for page := 1; page <= maxPages; page++ {
			s.pages.Delete(pageKey(key, page))
		}
		slog.Debug("search cache eviction", "scope", key[len(key)-12:], "reason", reason)
	}})
	return s
}
func sessionKey(input Input, version int64) string {
	body, _ := json.Marshal(struct {
		Input    Input
		Version  int64
		PageSize int
	}{input, version, 20})
	sum := sha256.Sum256(body)
	return "search:v1:" + hex.EncodeToString(sum[:])
}
func pageKey(session string, page int) string {
	return fmt.Sprintf("%s:page:%02d:size:20", session, page)
}
func (s *Service) Close() error {
	s.sessions.Purge()
	s.pages.Purge()
	return errors.Join(s.sessions.Close(), s.pages.Close())
}
func (s *Service) invalidate(id string, expired bool) {
	if !s.sessions.Delete(id) {
		return
	}
	if expired {
		s.expirations.Add(1)
	} else {
		s.invalidations.Add(1)
	}
	// hot's manual Delete does not invoke its eviction callback.
	for page := 1; page <= maxPages; page++ {
		s.pages.Delete(pageKey(id, page))
	}
	slog.Debug("search cache invalidation", "scope", id[len(id)-12:], "expired", expired)
}
func (s *Service) Stats() CacheMetrics {
	requests := s.remoteRequests.Load()
	duration := s.remoteDuration.Load()
	average := int64(0)
	if completed := s.remoteCompleted.Load(); completed > 0 {
		average = duration / completed
	}
	return CacheMetrics{Algorithm: "FIFO", SessionCapacity: s.sessionCapacity, PageCapacity: s.sessionCapacity * maxPages, TTLMS: s.ttl.Milliseconds(), Sessions: s.sessions.Stats(), Pages: s.pages.Stats(), CapacityEvictions: s.capacityEvictions.Load(), Expirations: s.expirations.Load(), Invalidations: s.invalidations.Load(), RemoteRequests: requests, RemoteCompleted: s.remoteCompleted.Load(), RemoteFailures: s.remoteFailures.Load(), RemoteDurationMS: duration, RemoteAverageMS: average}
}
func validate(input *Input) error {
	input.Keyword = strings.TrimSpace(input.Keyword)
	if input.Sort == "" {
		input.Sort = SortGeneral
	}
	if input.RequestID == "" || len(input.RequestID) > 128 || input.AccountID == "" || input.Keyword == "" || utf8.RuneCountInString(input.Keyword) > 100 {
		return errors.New("请填写关键词并选择搜索账号")
	}
	if input.Kind < 0 || input.Kind > 2 || input.Time < 0 || input.Time > 3 || input.Range < 0 || input.Range > 3 {
		return errors.New("搜索筛选参数无效")
	}
	switch input.Sort {
	case SortGeneral, SortLatest, SortLikes, SortComments, SortCollections:
	default:
		return errors.New("搜索排序无效")
	}
	return nil
}
func (s *Service) account(ctx context.Context, id string, version int64) (int64, error) {
	a, err := s.accounts.SessionAccount(ctx, id)
	if err != nil {
		return 0, err
	}
	if !a.Enabled || !a.HasCookie || a.Status == accounts.Expired || a.Status == accounts.Restricted || a.Status == accounts.Disabled || a.Status == accounts.Error {
		return 0, errors.New("搜索账号不可用，请更新或校验账号")
	}
	if version != 0 && a.CredentialVersion != version {
		return 0, errors.New("搜索账号凭据已改变，请重新搜索")
	}
	return a.CredentialVersion, nil
}
func (s *Service) Start(ctx context.Context, input Input) (Page, error) {
	if err := validate(&input); err != nil {
		return Page{}, err
	}
	version, err := s.account(ctx, input.AccountID, 0)
	if err != nil {
		return Page{}, err
	}
	a, err := s.accounts.SessionAccount(ctx, input.AccountID)
	if err != nil {
		return Page{}, err
	}
	if a.CredentialVersion != version {
		return Page{}, accounts.ErrChanged
	}
	if a.Platform != site.XHS && a.Platform != site.Douyin {
		return Page{}, errors.New("该平台暂不支持作品搜索")
	}
	if a.Platform == site.Douyin && (input.Sort == SortComments || input.Sort == SortCollections) {
		return Page{}, errors.New("抖音不支持该搜索排序")
	}
	s.mu.Lock()
	key := sessionKey(input, version)
	v, ok := s.sessions.Get(key)
	if ok && !s.clock().Before(v.expires) {
		s.invalidate(key, true)
		ok = false
	}
	if !ok {
		v = &session{platform: a.Platform, cursors: map[string]bool{}, input: input, version: version, key: key, refs: make(map[string]content.NoteRef), expires: s.clock().Add(s.ttl)}
		s.sessions.Set(key, v)
	}
	s.mu.Unlock()
	return s.page(ctx, key, v, 1)
}
func (s *Service) get(id string) (*session, error) {
	v, ok := s.sessions.Get(id)
	if !ok {
		return nil, ErrExpired
	}
	if !s.clock().Before(v.expires) {
		s.invalidate(id, true)
		return nil, ErrExpired
	}
	return v, nil
}
func (s *Service) Next(ctx context.Context, input PageInput) (Page, error) {
	v, err := s.get(input.SessionID)
	if err != nil {
		return Page{}, err
	}
	return s.page(ctx, input.SessionID, v, input.Page)
}
func (s *Service) live(id string, v *session) bool {
	current, ok := s.sessions.Get(id)
	return ok && current == v && s.clock().Before(v.expires)
}
func (s *Service) page(ctx context.Context, id string, v *session, page int) (Page, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, err := s.account(ctx, v.input.AccountID, v.version); err != nil {
		s.invalidate(id, false)
		return Page{}, err
	}
	if err := ctx.Err(); err != nil {
		return Page{}, err
	}
	if !s.live(id, v) {
		return Page{}, ErrExpired
	}
	if page < 1 || page > maxPages || page > v.loadedPages+1 {
		return Page{}, errors.New("搜索页码无效")
	}
	key := pageKey(id, page)
	if cached, ok := s.pages.Get(key); ok {
		cached.CacheHit = true
		cached.LoadedPages = v.loadedPages
		slog.Debug("search page", "scope", id[len(id)-12:], "page", page, "cache_hit", true)
		return copyPage(cached), nil
	}
	if page <= v.loadedPages {
		return Page{}, ErrExpired
	}
	if v.loadedPages > 0 && !v.hasMore {
		return Page{}, errors.New("没有更多搜索结果")
	}
	request, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	if v.searchID == "" {
		searchID, err := s.fetcher.SearchID(request, v.input.AccountID, v.version)
		if err != nil {
			return Page{}, err
		}
		v.searchID = searchID
	}
	started := time.Now()
	s.remoteRequests.Add(1)
	result, err := s.fetcher.Fetch(request, v.input.AccountID, v.version, v.input.Keyword, FetchOptions{Cursor: v.cursor, SearchID: v.searchID, Page: page, PageSize: 20, Sort: v.input.Sort, Kind: v.input.Kind, Time: v.input.Time, Range: v.input.Range})
	duration := time.Since(started).Milliseconds()
	s.remoteDuration.Add(duration)
	s.remoteCompleted.Add(1)
	slog.Debug("search page", "scope", id[len(id)-12:], "page", page, "cache_hit", false, "duration_ms", duration, "success", err == nil)
	if err != nil {
		s.remoteFailures.Add(1)
		return Page{}, err
	}
	if _, err := s.account(ctx, v.input.AccountID, v.version); err != nil {
		s.invalidate(id, false)
		return Page{}, err
	}
	if err := ctx.Err(); err != nil {
		return Page{}, err
	}
	if !s.live(id, v) {
		return Page{}, ErrExpired
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.live(id, v) {
		return Page{}, ErrExpired
	}
	if v.platform == site.Douyin && result.HasMore && (result.NextCursor == "" || result.NextCursor == v.cursor || v.cursors[result.NextCursor]) {
		return Page{}, errors.New("抖音搜索游标缺失或重复，请重新搜索")
	}
	out := Page{Platform: v.platform, SessionID: id, Page: page, Items: []content.SearchCard{}, HasMore: result.HasMore, Warnings: result.Warnings, FetchedAtMS: s.clock().UnixMilli(), ExpiresAtMS: v.expires.UnixMilli(), LoadedPages: page}
	for _, entry := range result.Items {
		if old, ok := v.refs[entry.Card.ID]; ok {
			if old.Token == "" && entry.Ref.Token != "" {
				v.refs[entry.Card.ID] = entry.Ref
			}
			continue
		}
		if len(v.refs) >= maxNotes {
			break
		}
		v.refs[entry.Card.ID] = entry.Ref
		out.Items = append(out.Items, entry.Card)
	}
	if out.HasMore && (page >= maxPages || len(v.refs) >= maxNotes) {
		out.HasMore = false
		out.LimitReason = "达到本次搜索50页或1000条上限"
	}
	v.cursor = result.NextCursor
	if result.NextCursor != "" {
		v.cursors[result.NextCursor] = true
	}
	if result.SearchID != "" {
		v.searchID = result.SearchID
	}
	v.loadedPages = page
	v.hasMore = out.HasMore
	s.pages.SetWithTTL(key, out, v.expires.Sub(s.clock()))
	return copyPage(out), nil
}
func copyPage(page Page) Page {
	page.Items = slices.Clone(page.Items)
	page.Warnings = slices.Clone(page.Warnings)
	return page
}

// Resolve returns references only to the trusted parse bridge, never to a webview DTO.
func (s *Service) Resolve(ctx context.Context, input Selection) (site.Platform, string, int64, []content.NoteRef, error) {
	v, err := s.get(input.SessionID)
	if err != nil {
		return site.Unknown, "", 0, nil, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(input.NoteIDs) < 1 || len(input.NoteIDs) > 200 || input.RequestID == "" || len(input.RequestID) > 128 {
		return site.Unknown, "", 0, nil, errors.New("每次请选择1至200条笔记")
	}
	if !s.live(input.SessionID, v) {
		return site.Unknown, "", 0, nil, ErrExpired
	}
	if _, err := s.account(ctx, v.input.AccountID, v.version); err != nil {
		s.invalidate(input.SessionID, false)
		return site.Unknown, "", 0, nil, err
	}
	refs := []content.NoteRef{}
	seen := map[string]bool{}
	for _, id := range input.NoteIDs {
		ref, ok := v.refs[id]
		if !ok {
			return site.Unknown, "", 0, nil, errors.New("笔记不属于本次搜索，请重新选择")
		}
		if !seen[id] {
			refs = append(refs, ref)
			seen[id] = true
		}
	}
	return v.platform, v.input.AccountID, v.version, refs, nil
}

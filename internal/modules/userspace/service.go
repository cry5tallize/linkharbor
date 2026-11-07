package userspace

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/cry5tallize/xhs_spider_desktop/internal/cachex"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/accounts"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
	"github.com/cry5tallize/xhs_spider_desktop/internal/xhsapi"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/cry5tallize/xhs_spider_desktop/internal/content"
)

const pageSize = 30
const maxPages = 50

var ErrExpired = errors.New("用户列表会话已过期，请刷新用户空间")

type session struct {
	mu       sync.Mutex
	account  string
	version  int64
	platform site.Platform
	ref      content.UserRef
	kind     Kind
	expires  time.Time
	loaded   int
	cursor   string
	seen     map[string]bool
	refs     map[string]content.NoteRef
	hasMore  bool
	total    *int64
}
type requestCounter struct{ requests, failures, completed, duration atomic.Int64 }
type Service struct {
	mu                                    sync.Mutex
	profileMu                             sync.Mutex
	accounts                              AccountSource
	fetcher                               Fetcher
	clock                                 func() time.Time
	ttl                                   time.Duration
	capacity                              int
	profiles                              cachex.Cachex[string, Profile]
	sessions                              cachex.Cachex[string, *session]
	pages                                 cachex.Cachex[string, Page]
	evictions, expirations, invalidations atomic.Int64
	requests                              [3]requestCounter
}

func NewService(a AccountSource, f Fetcher) *Service { return newService(a, f, 30*time.Minute, 8) }
func newService(a AccountSource, f Fetcher, ttl time.Duration, capacity int) *Service {
	s := &Service{accounts: a, fetcher: f, clock: time.Now, ttl: ttl, capacity: capacity}
	s.profiles = cachex.New(cachex.HotConfig[string, Profile]{Algorithm: cachex.FIFO, Capacity: 64, TTL: ttl, OnEvict: func(key string, _ Profile, reason cachex.EvictionReason) { s.evicted(key, reason) }})
	s.pages = cachex.New(cachex.HotConfig[string, Page]{Algorithm: cachex.FIFO, Capacity: capacity * maxPages, TTL: ttl})
	s.sessions = cachex.New(cachex.HotConfig[string, *session]{Algorithm: cachex.FIFO, Capacity: capacity, TTL: ttl, OnEvict: func(key string, _ *session, reason cachex.EvictionReason) { s.clearPages(key); s.evicted(key, reason) }})
	return s
}
func (s *Service) evicted(key string, reason cachex.EvictionReason) {
	switch reason {
	case cachex.EvictionReasonCapacity:
		s.evictions.Add(1)
	case cachex.EvictionReasonTTL:
		s.expirations.Add(1)
	default:
		s.invalidations.Add(1)
	}
	slog.Debug("user cache eviction", "scope", key[len(key)-12:], "reason", reason)
}
func digest(value any) string {
	raw, _ := json.Marshal(value)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}
func listKey(input Input, platform site.Platform, ref content.UserRef, version int64) string {
	return "user:list:v1:" + input.Kind.String() + ":" + digest(struct {
		Account, Request string
		Version          int64
		Platform         site.Platform
		Ref              content.UserRef
		Size             int
	}{input.AccountID, input.RequestID, version, platform, ref, pageSize})
}
func profileKey(account, id string, platform site.Platform, version int64) string {
	return "user:profile:v1:" + digest(struct {
		Account, ID string
		Version     int64
		Platform    site.Platform
	}{account, id, version, platform})
}
func pageKey(id string, page int) string {
	return fmt.Sprintf("%s:page:%02d:size:%d", id, page, pageSize)
}

// parseUser reports the platform and the author reference for a pasted link.
//
// 小红书 links carry access parameters that have to be preserved, so that side
// keeps its own parser; Kuaishou only needs the author id out of the path.
func parseUser(input string) (site.Platform, content.UserRef, error) {
	input = strings.TrimSpace(input)
	if len(input) > 8192 {
		return site.Unknown, content.UserRef{}, errors.New("用户主页链接过长")
	}
	platform, id, ok := site.AuthorRef(input)
	if !ok {
		return site.Unknown, content.UserRef{}, errors.New("请输入小红书或快手的用户主页链接，或用户 ID")
	}
	if platform == site.Kuaishou {
		if len(id) > 128 {
			return site.Unknown, content.UserRef{}, errors.New("快手作者 ID 无效")
		}
		return site.Kuaishou, content.UserRef{ID: id}, nil
	}
	ref, err := xhsapi.ParseUserURL(input)
	if err != nil || len(ref.Token) > 4096 || len(ref.Source) > 128 {
		return site.Unknown, content.UserRef{}, errors.New("请输入有效的用户主页链接或24位用户 ID")
	}
	ref.ID = strings.ToLower(ref.ID)
	return site.XHS, ref, nil
}
func (s *Service) account(ctx context.Context, id string, version int64, platform site.Platform) (int64, error) {
	a, err := s.accounts.SessionAccount(ctx, id)
	if err != nil {
		return 0, err
	}
	if !a.Enabled || !a.HasCookie || a.Status == accounts.Expired || a.Status == accounts.Restricted || a.Status == accounts.Disabled || a.Status == accounts.Error {
		return 0, errors.New("访问账号不可用，请更新或校验账号")
	}
	if a.Platform != platform {
		return 0, errors.New("访问账号属于其他平台，请换一个同平台的账号")
	}
	if version != 0 && a.CredentialVersion != version {
		return 0, errors.New("账号凭据已改变，请刷新用户空间")
	}
	return a.CredentialVersion, nil
}
func (s *Service) request(kind string) *requestCounter {
	if kind == "posted" {
		return &s.requests[1]
	}
	if kind == "collected" {
		return &s.requests[2]
	}
	return &s.requests[0]
}
func (s *Service) tracked(kind string, call func() error) error {
	c := s.request(kind)
	c.requests.Add(1)
	start := time.Now()
	err := call()
	elapsed := time.Since(start).Milliseconds()
	c.duration.Add(elapsed)
	if err != nil {
		c.failures.Add(1)
	}
	c.completed.Add(1)
	slog.Debug("user request", "kind", kind, "duration_ms", elapsed, "success", err == nil)
	return err
}
func (s *Service) Profile(ctx context.Context, input ProfileInput) (Profile, error) {
	platform, ref, err := parseUser(input.UserURL)
	if err != nil {
		return Profile{}, err
	}
	if input.AccountID == "" {
		return Profile{}, errors.New("请选择访问账号")
	}
	version, err := s.account(ctx, input.AccountID, input.CredentialVersion, platform)
	if err != nil {
		return Profile{}, err
	}
	s.profileMu.Lock()
	defer s.profileMu.Unlock()
	if err = ctx.Err(); err != nil {
		return Profile{}, err
	}
	key := profileKey(input.AccountID, ref.ID, platform, version)
	if input.Refresh && s.profiles.Delete(key) {
		s.invalidations.Add(1)
	}
	if cached, ok := s.profiles.Get(key); ok {
		if s.clock().UnixMilli() < cached.ExpiresAtMS {
			cached.CacheHit = true
			return cached, nil
		}
		if s.profiles.Delete(key) {
			s.expirations.Add(1)
		}
	}
	request, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	var user content.UserProfile
	err = s.tracked("profile", func() error {
		var e error
		user, e = s.fetcher.Profile(request, platform, input.AccountID, version, ref.ID)
		return e
	})
	if err != nil {
		return Profile{}, err
	}
	if _, err = s.account(ctx, input.AccountID, version, platform); err != nil {
		return Profile{}, err
	}
	if err = ctx.Err(); err != nil {
		return Profile{}, err
	}
	now := s.clock()
	out := Profile{User: user, Platform: platform, FetchedAtMS: now.UnixMilli(), ExpiresAtMS: now.Add(s.ttl).UnixMilli()}
	s.profiles.Set(key, out)
	return out, nil
}
func (s *Service) clearPages(id string) {
	for n := 1; n <= maxPages; n++ {
		s.pages.Delete(pageKey(id, n))
	}
}
func (s *Service) drop(id string, v *session, expired bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	current, ok := s.sessions.Get(id)
	if !ok || current != v || !s.sessions.Delete(id) {
		return
	}
	s.clearPages(id)
	if expired {
		s.expirations.Add(1)
	} else {
		s.invalidations.Add(1)
	}
}
func (s *Service) live(id string, v *session) bool {
	current, ok := s.sessions.Get(id)
	return ok && current == v && s.clock().Before(v.expires)
}
func (s *Service) Start(ctx context.Context, input Input) (Page, error) {
	if input.RequestID == "" || len(input.RequestID) > 128 || input.AccountID == "" || (input.Kind != Posted && input.Kind != Collected) {
		return Page{}, errors.New("用户列表请求参数无效")
	}
	platform, ref, err := parseUser(input.UserURL)
	if err != nil {
		return Page{}, err
	}
	// Kuaishou has no public "collected" listing in this client, so the tab is
	// reported instead of silently returning the author's own works.
	if platform == site.Kuaishou && input.Kind == Collected {
		return Page{}, errors.New("快手暂不支持查看收藏列表，请切到「发布」")
	}
	version, err := s.account(ctx, input.AccountID, input.CredentialVersion, platform)
	if err != nil {
		return Page{}, err
	}
	key := listKey(input, platform, ref, version)
	s.mu.Lock()
	v, ok := s.sessions.Get(key)
	if ok && !s.clock().Before(v.expires) {
		s.sessions.Delete(key)
		s.clearPages(key)
		s.expirations.Add(1)
		ok = false
	}
	if !ok {
		v = &session{account: input.AccountID, version: version, platform: platform, ref: ref, kind: input.Kind, expires: s.clock().Add(s.ttl), seen: map[string]bool{}, refs: map[string]content.NoteRef{}}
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
		s.drop(id, v, true)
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
func copyPage(out Page) Page {
	out.Items = slices.Clone(out.Items)
	out.Warnings = slices.Clone(out.Warnings)
	if out.Total != nil {
		total := *out.Total
		out.Total = &total
	}
	return out
}
func (s *Service) page(ctx context.Context, id string, v *session, n int) (Page, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, err := s.account(ctx, v.account, v.version, v.platform); err != nil {
		s.drop(id, v, false)
		return Page{}, err
	}
	if err := ctx.Err(); err != nil {
		return Page{}, err
	}
	if !s.live(id, v) {
		return Page{}, ErrExpired
	}
	if n < 1 || n > maxPages || n > v.loaded+1 {
		return Page{}, errors.New("页码无效，请顺序获取新页")
	}
	key := pageKey(id, n)
	if cached, ok := s.pages.Get(key); ok {
		cached.CacheHit = true
		cached.LoadedPages = v.loaded
		slog.Debug("user page", "scope", id[len(id)-12:], "kind", v.kind, "page", n, "cache_hit", true)
		return copyPage(cached), nil
	}
	if n <= v.loaded {
		return Page{}, ErrExpired
	}
	if v.loaded > 0 && !v.hasMore {
		return Page{}, errors.New("没有更多笔记")
	}
	request, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	var result content.UserNotesPage
	err := s.tracked(v.kind.String(), func() error {
		var e error
		result, e = s.fetcher.Fetch(request, v.platform, v.account, v.version, v.ref, v.kind, v.cursor)
		return e
	})
	if err != nil {
		return Page{}, err
	}
	if len(result.Items) > 200 {
		return Page{}, errors.New("用户列表单页笔记数量超出请求上限")
	}
	if result.HasMore && (result.Cursor == "" || v.seen[result.Cursor] || result.Cursor == v.cursor) {
		return Page{}, errors.New("列表返回无效或重复游标，请刷新用户空间")
	}
	if _, err = s.account(ctx, v.account, v.version, v.platform); err != nil {
		s.drop(id, v, false)
		return Page{}, err
	}
	if err = ctx.Err(); err != nil {
		return Page{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.live(id, v) {
		return Page{}, ErrExpired
	}
	remaining := v.expires.Sub(s.clock())
	if remaining <= 0 {
		return Page{}, ErrExpired
	}
	out := Page{SessionID: id, UserID: v.ref.ID, Platform: v.platform, Kind: v.kind, Page: n, Items: []content.SearchCard{}, Warnings: slices.Clone(result.Warnings), HasMore: result.HasMore, FetchedAtMS: s.clock().UnixMilli(), ExpiresAtMS: v.expires.UnixMilli(), LoadedPages: n}
	for _, entry := range result.Items {
		if old, ok := v.refs[entry.Card.ID]; ok {
			if old.Token == "" && entry.Ref.Token != "" {
				v.refs[entry.Card.ID] = entry.Ref
			}
			continue
		}
		v.refs[entry.Card.ID] = entry.Ref
		out.Items = append(out.Items, entry.Card)
	}
	if result.Total != nil && *result.Total >= int64(len(v.refs)) {
		total := *result.Total
		v.total = &total
	}
	if v.total != nil && *v.total < int64(len(v.refs)) {
		v.total = nil
		out.Warnings = append(out.Warnings, "列表总数与已加载笔记不一致，未作为总数展示")
	}
	out.Total = v.total
	if n == maxPages && out.HasMore {
		out.HasMore = false
		out.LimitReason = "已达到本次浏览50页上限，请刷新用户空间"
	}
	v.loaded, v.cursor, v.hasMore = n, result.Cursor, out.HasMore
	if result.Cursor != "" {
		v.seen[result.Cursor] = true
	}
	s.pages.SetWithTTL(key, copyPage(out), remaining)
	slog.Debug("user page", "scope", id[len(id)-12:], "kind", v.kind, "page", n, "items", len(out.Items), "cache_hit", false)
	return copyPage(out), nil
}
func (s *Service) Resolve(ctx context.Context, input Selection) (site.Platform, string, int64, []content.NoteRef, error) {
	v, err := s.get(input.SessionID)
	if err != nil {
		return site.Unknown, "", 0, nil, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if !s.live(input.SessionID, v) {
		return site.Unknown, "", 0, nil, ErrExpired
	}
	if len(input.NoteIDs) < 1 || len(input.NoteIDs) > 200 || input.RequestID == "" || len(input.RequestID) > 128 {
		return site.Unknown, "", 0, nil, errors.New("每次请选择1至200条笔记")
	}
	if _, err = s.account(ctx, v.account, v.version, v.platform); err != nil {
		s.drop(input.SessionID, v, false)
		return site.Unknown, "", 0, nil, err
	}
	refs := []content.NoteRef{}
	seen := map[string]bool{}
	for _, id := range input.NoteIDs {
		ref, ok := v.refs[id]
		if !ok {
			return site.Unknown, "", 0, nil, errors.New("笔记不属于当前用户列表")
		}
		if !seen[id] {
			refs = append(refs, ref)
			seen[id] = true
		}
	}
	return v.platform, v.account, v.version, refs, nil
}
func (s *Service) Stats() CacheMetrics {
	out := CacheMetrics{Algorithm: "FIFO", TTLMS: s.ttl.Milliseconds(), ProfileCapacity: 64, SessionCapacity: s.capacity, PageCapacity: s.capacity * maxPages, Profiles: s.profiles.Stats(), Sessions: s.sessions.Stats(), Pages: s.pages.Stats(), CapacityEvictions: s.evictions.Load(), Expirations: s.expirations.Load(), Invalidations: s.invalidations.Load(), Requests: []RequestMetrics{}}
	for i, kind := range []string{"profile", "posted", "collected"} {
		c := &s.requests[i]
		done := c.completed.Load()
		duration := c.duration.Load()
		avg := int64(0)
		if done > 0 {
			avg = duration / done
		}
		out.Requests = append(out.Requests, RequestMetrics{Kind: kind, Requests: c.requests.Load(), Failures: c.failures.Load(), Completed: done, AverageMS: avg, DurationMS: duration})
	}
	return out
}
func (s *Service) Close() error {
	s.sessions.Purge()
	s.pages.Purge()
	s.profiles.Purge()
	return errors.Join(s.sessions.Close(), s.pages.Close(), s.profiles.Close())
}

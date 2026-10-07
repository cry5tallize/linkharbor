package search

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/accounts"
	"github.com/cry5tallize/xhs_spider_desktop/internal/xhsapi"
)

const maxPages = 50
const maxNotes = 1000

var ErrExpired = errors.New("搜索会话已过期，请重新搜索")

type session struct {
	mu       sync.Mutex
	input    Input
	version  int64
	searchID string
	pages    []Page
	refs     map[string]xhsapi.NoteRef
	created  time.Time
}
type Service struct {
	mu       sync.Mutex
	sessions map[string]*session
	accounts AccountSource
	fetcher  Fetcher
	clock    func() time.Time
}

func NewService(accounts AccountSource, fetcher Fetcher) *Service {
	return &Service{sessions: make(map[string]*session), accounts: accounts, fetcher: fetcher, clock: time.Now}
}
func validate(input *Input) error {
	input.Keyword = strings.TrimSpace(input.Keyword)
	if input.Sort == "" {
		input.Sort = string(xhsapi.SortGeneral)
	}
	if input.RequestID == "" || len(input.RequestID) > 128 || input.AccountID == "" || input.Keyword == "" || utf8.RuneCountInString(input.Keyword) > 100 {
		return errors.New("请填写关键词并选择搜索账号")
	}
	if input.Kind < 0 || input.Kind > 2 || input.Time < 0 || input.Time > 3 || input.Range < 0 || input.Range > 3 {
		return errors.New("搜索筛选参数无效")
	}
	switch xhsapi.Sort(input.Sort) {
	case xhsapi.SortGeneral, xhsapi.SortLatest, xhsapi.SortLikes, xhsapi.SortComments, xhsapi.SortCollections:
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
	s.mu.Lock()
	for id, v := range s.sessions {
		if s.clock().Sub(v.created) >= 30*time.Minute {
			delete(s.sessions, id)
		}
	}
	v := s.sessions[input.RequestID]
	if v != nil && (v.input != input || v.version != version) {
		s.mu.Unlock()
		return Page{}, errors.New("搜索请求已改变，请重新搜索")
	}
	if v == nil {
		if len(s.sessions) >= 8 {
			var oldest string
			var at time.Time
			for id, v := range s.sessions {
				if oldest == "" || v.created.Before(at) {
					oldest = id
					at = v.created
				}
			}
			delete(s.sessions, oldest)
		}
		v = &session{input: input, version: version, refs: make(map[string]xhsapi.NoteRef), created: s.clock()}
		s.sessions[input.RequestID] = v
	}
	s.mu.Unlock()
	return s.page(ctx, input.RequestID, v, 1)
}
func (s *Service) get(id string) (*session, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.sessions[id]
	if v == nil || s.clock().Sub(v.created) >= 30*time.Minute {
		delete(s.sessions, id)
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
func (s *Service) page(ctx context.Context, id string, v *session, page int) (Page, error) {
	v.mu.Lock()
	defer v.mu.Unlock()
	if _, err := s.account(ctx, v.input.AccountID, v.version); err != nil {
		return Page{}, err
	}
	if err := ctx.Err(); err != nil {
		return Page{}, err
	}
	if page < 1 || page > maxPages || page > len(v.pages)+1 {
		return Page{}, errors.New("搜索页码无效")
	}
	if page <= len(v.pages) {
		return v.pages[page-1], nil
	}
	if len(v.pages) > 0 && !v.pages[len(v.pages)-1].HasMore {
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
	result, err := s.fetcher.Fetch(request, v.input.AccountID, v.version, v.input.Keyword, xhsapi.SearchNotesOptions{SearchID: v.searchID, Page: page, PageSize: 20, Sort: xhsapi.Sort(v.input.Sort), NoteType: xhsapi.NoteType(v.input.Kind), NoteTime: v.input.Time, NoteRange: v.input.Range})
	if err != nil {
		return Page{}, err
	}
	if _, err := s.account(ctx, v.input.AccountID, v.version); err != nil {
		return Page{}, err
	}
	if err := ctx.Err(); err != nil {
		return Page{}, err
	}
	out := Page{SessionID: id, Page: page, Items: []xhsapi.SearchCard{}, HasMore: result.HasMore, Warnings: result.Warnings}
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
	v.pages = append(v.pages, out)
	return out, nil
}

// Resolve returns references only to the trusted parse bridge, never to a webview DTO.
func (s *Service) Resolve(ctx context.Context, input Selection) (string, int64, []xhsapi.NoteRef, error) {
	v, err := s.get(input.SessionID)
	if err != nil {
		return "", 0, nil, err
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	if len(input.NoteIDs) < 1 || len(input.NoteIDs) > 200 || input.RequestID == "" || len(input.RequestID) > 128 {
		return "", 0, nil, errors.New("每次请选择1至200条笔记")
	}
	if _, err := s.account(ctx, v.input.AccountID, v.version); err != nil {
		return "", 0, nil, err
	}
	refs := []xhsapi.NoteRef{}
	seen := map[string]bool{}
	for _, id := range input.NoteIDs {
		ref, ok := v.refs[id]
		if !ok {
			return "", 0, nil, errors.New("笔记不属于本次搜索，请重新选择")
		}
		if !seen[id] {
			refs = append(refs, ref)
			seen[id] = true
		}
	}
	return v.input.AccountID, v.version, refs, nil
}

package router

import (
	"context"
	"errors"

	"github.com/cry5tallize/linkharbor/internal/content"
	"github.com/cry5tallize/linkharbor/internal/modules/accounts"
	"github.com/cry5tallize/linkharbor/internal/modules/search"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
)

// Search dispatches only through a validated, versioned account. Unsupported
// account platforms are rejected even if a caller skips the UI's filtering.
type Search struct {
	Accounts search.AccountSource
	XHS      search.Fetcher
	DY       search.Fetcher
}

func (s Search) fetcher(ctx context.Context, id string, version int64) (search.Fetcher, error) {
	a, err := s.Accounts.SessionAccount(ctx, id)
	if err != nil {
		return nil, err
	}
	if !a.Enabled || !a.HasCookie {
		return nil, accounts.ErrDisabled
	}
	if a.CredentialVersion != version {
		return nil, accounts.ErrChanged
	}
	switch a.Platform {
	case site.XHS:
		if s.XHS != nil {
			return s.XHS, nil
		}
	case site.Douyin:
		if s.DY != nil {
			return s.DY, nil
		}
	}
	return nil, errors.New("这个平台暂不支持作品搜索")
}
func (s Search) SearchID(ctx context.Context, id string, version int64) (string, error) {
	f, e := s.fetcher(ctx, id, version)
	if e != nil {
		return "", e
	}
	return f.SearchID(ctx, id, version)
}
func (s Search) Fetch(ctx context.Context, id string, version int64, keyword string, o search.FetchOptions) (content.SearchNotesPage, error) {
	f, e := s.fetcher(ctx, id, version)
	if e != nil {
		return content.SearchNotesPage{}, e
	}
	return f.Fetch(ctx, id, version, keyword, o)
}

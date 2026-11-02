package xhs

import (
	"context"
	"errors"
	"github.com/cry5tallize/xhs_spider_desktop/internal/content"
	"github.com/cry5tallize/xhs_spider_desktop/internal/xhsapi"
)

type SearchFetcher struct{ Sessions *Sessions }

func (f SearchFetcher) SearchID(ctx context.Context, account string, version int64) (string, error) {
	lease, err := f.Sessions.Acquire(ctx, account)
	if err != nil {
		return "", err
	}
	defer lease.Release()
	if lease.Version != version {
		return "", errors.New("搜索账号凭据已改变，请重新搜索")
	}
	return lease.Client.NewSearchID()
}
func (f SearchFetcher) Fetch(ctx context.Context, account string, version int64, keyword string, options xhsapi.SearchNotesOptions) (content.SearchNotesPage, error) {
	lease, err := f.Sessions.Acquire(ctx, account)
	if err != nil {
		return content.SearchNotesPage{}, errors.New("搜索账号不可用")
	}
	defer lease.Release()
	if lease.Version != version {
		return content.SearchNotesPage{}, errors.New("搜索账号凭据已改变，请重新搜索")
	}
	done, err := lease.Request()
	if err != nil {
		return content.SearchNotesPage{}, requestFailure(lease.Context, err)
	}
	defer done()
	response, err := lease.Client.SearchNotes(lease.Context, keyword, options)
	if err != nil {
		return content.SearchNotesPage{}, requestFailure(lease.Context, err)
	}
	return response.DecodeSearchNotes()
}

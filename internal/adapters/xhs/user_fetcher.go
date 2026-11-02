package xhs

import (
	"context"
	"errors"
	"fmt"
	"github.com/cry5tallize/xhs_spider_desktop/internal/content"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/notes"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/userspace"
	"github.com/cry5tallize/xhs_spider_desktop/internal/xhsapi"
)

type UserFetcher struct{ Sessions *Sessions }

func (f UserFetcher) response(ctx context.Context, account string, version int64, call func(context.Context, *xhsapi.Client) (*xhsapi.Response, error)) (*xhsapi.Response, error) {
	l, err := f.Sessions.Acquire(ctx, account)
	if err != nil {
		return nil, errors.New("访问账号不可用")
	}
	defer l.Release()
	if l.Version != version {
		return nil, errors.New("账号凭据已改变，请刷新用户空间")
	}
	done, err := l.Request()
	if err != nil {
		return nil, requestFailure(l.Context, err)
	}
	defer done()
	r, err := call(l.Context, l.Client)
	if err != nil {
		return nil, requestFailure(l.Context, err)
	}
	return r, nil
}
func (f UserFetcher) Profile(ctx context.Context, platform site.Platform, account string, version int64, id string) (content.UserProfile, error) {
	if platform != site.XHS {
		return content.UserProfile{}, errors.New("这个账号不属于小红书")
	}
	r, err := f.response(ctx, account, version, func(ctx context.Context, c *xhsapi.Client) (*xhsapi.Response, error) { return c.GetUserInfo(ctx, id) })
	if err != nil {
		return content.UserProfile{}, err
	}
	return r.DecodeUserProfile(id)
}
func (f UserFetcher) Fetch(ctx context.Context, platform site.Platform, account string, version int64, ref content.UserRef, kind userspace.Kind, cursor string) (content.UserNotesPage, error) {
	if platform != site.XHS {
		return content.UserNotesPage{}, errors.New("这个账号不属于小红书")
	}
	r, err := f.response(ctx, account, version, func(ctx context.Context, c *xhsapi.Client) (*xhsapi.Response, error) {
		options := xhsapi.UserNotesOptions{Num: 30, Cursor: cursor, Token: ref.Token, Source: ref.Source}
		if kind == userspace.Collected {
			return c.GetUserCollectedNotes(ctx, ref.ID, options)
		}
		return c.GetUserNotes(ctx, ref.ID, options)
	})
	if err != nil {
		var failure *notes.Failure
		if kind == userspace.Collected && errors.As(err, &failure) && failure.Kind == notes.ErrorRestricted {
			return content.UserNotesPage{}, fmt.Errorf("收藏列表不可访问，可能未公开或账号权限受限：%w", err)
		}
		return content.UserNotesPage{}, err
	}
	return r.DecodeUserNotes()
}

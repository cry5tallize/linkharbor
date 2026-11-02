package xhs

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/cry5tallize/xhs_spider_desktop/internal/content"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/notes"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/parsing"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
	"github.com/cry5tallize/xhs_spider_desktop/internal/xhsapi"
)

type CollectionFetcher struct {
	NoteFetcher
	client    *http.Client
	transport *http.Transport
}

func NewCollectionFetcher(s *Sessions) *CollectionFetcher {
	t := http.DefaultTransport.(*http.Transport).Clone()
	t.ResponseHeaderTimeout = 10 * time.Second
	t.MaxIdleConns = 4
	t.MaxIdleConnsPerHost = 2
	f := &CollectionFetcher{NoteFetcher: NoteFetcher{Sessions: s}, transport: t}
	f.client = &http.Client{Transport: t, Timeout: 15 * time.Second, CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 || !parsing.IsAllowedInput(req.URL.String()) {
			return errors.New("invalid share redirect")
		}
		return nil
	}}
	return f
}
func (f *CollectionFetcher) Close() error { f.transport.CloseIdleConnections(); return nil }
func (f *CollectionFetcher) ExpandURL(ctx context.Context, platform site.Platform, input string) (string, error) {
	if platform != site.XHS {
		return "", &notes.Failure{Kind: notes.ErrorResponse, Message: "这个链接属于其他平台"}
	}
	if !parsing.IsAllowedInput(input) {
		return "", &notes.Failure{Kind: notes.ErrorResponse, Message: "输入不是支持的小红书链接或 ID"}
	}
	u, err := url.Parse(input)
	if err != nil {
		return "", err
	}
	if u.Host == "" || strings.HasSuffix(strings.ToLower(u.Hostname()), "xiaohongshu.com") {
		return input, nil
	}
	req, err := http.NewRequestWithContext(ctx, "GET", input, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	r, err := f.client.Do(req)
	if err != nil {
		return "", &notes.Failure{Kind: notes.ErrorNetwork, Message: "短链接展开失败，请使用完整链接", Retryable: true}
	}
	defer r.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(r.Body, 4096))
	final := r.Request.URL.String()
	if !parsing.IsAllowedInput(final) || strings.Contains(r.Request.URL.Hostname(), "xhslink") {
		return "", &notes.Failure{Kind: notes.ErrorResponse, Message: "短链接没有跳转到有效笔记或用户页面"}
	}
	return final, nil
}
func (f *CollectionFetcher) FetchUser(ctx context.Context, account string, platform site.Platform, id string) (parsing.User, error) {
	if platform != site.XHS {
		return parsing.User{}, &notes.Failure{Kind: notes.ErrorAccount, Message: "这个账号不属于小红书"}
	}
	l, err := f.Sessions.Acquire(ctx, account)
	if err != nil {
		return parsing.User{}, &notes.Failure{Kind: notes.ErrorAccount, Message: "账号不可用"}
	}
	defer l.Release()
	done, err := l.Request()
	if err != nil {
		return parsing.User{}, requestFailure(l.Context, err)
	}
	defer done()
	r, err := l.Client.GetUserInfo(l.Context, id)
	if err != nil {
		return parsing.User{}, requestFailure(l.Context, err)
	}
	var d struct {
		Basic struct {
			Nickname  string `json:"nickname"`
			Avatar    string `json:"images"`
			AvatarAlt string `json:"imageb"`
		} `json:"basic_info"`
	}
	if err = r.DecodeData(&d); err != nil {
		return parsing.User{}, &notes.Failure{Kind: notes.ErrorResponse, Message: "用户信息格式不完整"}
	}
	avatar := d.Basic.Avatar
	if avatar == "" {
		avatar = d.Basic.AvatarAlt
	}
	return parsing.User{ID: id, Nickname: d.Basic.Nickname, AvatarURL: avatar, Raw: r.Data, CredentialVersion: l.Version}, nil
}
func (f *CollectionFetcher) FetchUserPage(ctx context.Context, account string, platform site.Platform, ref content.UserRef, cursor string) (parsing.UserPage, error) {
	if platform != site.XHS {
		return parsing.UserPage{}, &notes.Failure{Kind: notes.ErrorAccount, Message: "这个账号不属于小红书"}
	}
	l, err := f.Sessions.Acquire(ctx, account)
	if err != nil {
		return parsing.UserPage{}, &notes.Failure{Kind: notes.ErrorAccount, Message: "账号不可用"}
	}
	defer l.Release()
	done, err := l.Request()
	if err != nil {
		return parsing.UserPage{}, requestFailure(l.Context, err)
	}
	defer done()
	r, err := l.Client.GetUserNotes(l.Context, ref.ID, xhsapi.UserNotesOptions{Num: 30, Cursor: cursor, Token: ref.Token, Source: ref.Source})
	if err != nil {
		return parsing.UserPage{}, requestFailure(l.Context, err)
	}
	return decodeUserPage(r, l.Version)
}
func decodeUserPage(r *xhsapi.Response, version int64) (parsing.UserPage, error) {
	p, err := r.DecodeUserNotesStrict()
	if err != nil {
		return parsing.UserPage{}, &notes.Failure{Kind: notes.ErrorResponse, Message: err.Error()}
	}
	out := parsing.UserPage{Cursor: p.Cursor, HasMore: p.HasMore, CredentialVersion: version, Notes: []parsing.UserNote{}}
	for _, item := range p.Items {
		out.Notes = append(out.Notes, parsing.UserNote{Ref: item.Ref, Title: item.Card.Title, RawKind: item.Card.Kind, PublishedAtMS: item.PublishedAtMS})
	}
	return out, nil
}

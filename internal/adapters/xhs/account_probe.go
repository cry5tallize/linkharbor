package xhs

import (
	"context"
	"errors"

	"github.com/cry5tallize/linkharbor/internal/modules/accounts"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
	xhssdk "github.com/cry5tallize/linkharbor/internal/platform/xhs"
	xhscore "github.com/cry5tallize/linkharbor/internal/platform/xhs/core"
)

type AccountProbe struct{ Sessions *Sessions }

func (AccountProbe) CheckCookie(platform site.Platform, raw string) error {
	if platform != site.XHS {
		return errors.New("这份 Cookie 属于其他平台")
	}
	if _, err := xhscore.NewSession(raw, xhscore.SessionOptions{}); err != nil {
		return errors.New("Cookie 格式错误，需要有效的 a1 和 web_session")
	}
	return nil
}

func (p AccountProbe) CheckAccount(ctx context.Context, id string, platform site.Platform) (accounts.Identity, accounts.Status, int64, error) {
	if platform != site.XHS {
		return accounts.Identity{}, accounts.Error, 0, errors.New("这份 Cookie 属于其他平台")
	}
	lease, err := p.Sessions.Acquire(ctx, id)
	if err != nil {
		return accounts.Identity{}, accounts.Error, 0, err
	}
	defer lease.Release()
	done, err := lease.Request()
	if err != nil {
		return accounts.Identity{}, accounts.Error, lease.Version, err
	}
	defer done()
	response, err := lease.Client.GetMe(lease.Context)
	if err != nil {
		if errors.Is(context.Cause(lease.Context), accounts.ErrChanged) {
			return accounts.Identity{}, accounts.Error, lease.Version, accounts.ErrChanged
		}
		var apiErr *xhssdk.APIError
		if errors.As(err, &apiErr) {
			if apiErr.StatusCode == 401 {
				return accounts.Identity{}, accounts.Expired, lease.Version, errors.New("Cookie 已失效，请更新")
			}
			if apiErr.StatusCode == 403 {
				return accounts.Identity{}, accounts.Restricted, lease.Version, errors.New("账号访问受限，请稍后重试")
			}
		}
		return accounts.Identity{}, accounts.Error, lease.Version, errors.New("账号校验失败，请检查网络或更新 Cookie")
	}
	var data struct {
		UserID    string `json:"user_id"`
		Nickname  string `json:"nickname"`
		AvatarURL string `json:"images"`
	}
	if err = response.DecodeData(&data); err != nil {
		return accounts.Identity{}, accounts.Error, lease.Version, errors.New("账号响应无法解析")
	}
	return accounts.Identity{UserID: data.UserID, Nickname: data.Nickname, AvatarURL: data.AvatarURL}, accounts.Valid, lease.Version, nil
}

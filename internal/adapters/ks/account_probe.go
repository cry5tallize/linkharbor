package ks

import (
	"context"
	"errors"
	"strings"

	"github.com/cry5tallize/xhs_spider_desktop/internal/ks/kuaishou"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/accounts"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
)

// AccountProbe validates a Kuaishou credential for the accounts module.
type AccountProbe struct{ Sessions *Sessions }

// Session tickets live under different names on each site, and which one a user
// has depends on where they logged in.
var sessionTickets = []string{
	"kuaishou.server.webday7_st", // www.kuaishou.com
	"kuaishou.live.web_st",       // live.kuaishou.com
}

// CheckCookie inspects the pasted text before it is stored.
//
// It deliberately does not demand both tickets: a www-only cookie parses videos
// and lists an author's works, and a live-only cookie serves image sets. Only a
// value carrying no session at all is rejected, with the site names spelled out
// so the user knows what to copy.
func (AccountProbe) CheckCookie(platform site.Platform, raw string) error {
	if platform != site.Kuaishou {
		return errors.New("这份 Cookie 属于其他平台")
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return errors.New("Cookie 不能为空")
	}
	if strings.ContainsAny(trimmed, "\r\n") {
		return errors.New("Cookie 必须是单行文本")
	}
	if !hasSessionTicket(trimmed) {
		return errors.New("Cookie 里没有快手会话：请在 www.kuaishou.com 登录后复制，至少需要 kuaishou.server.webday7_st")
	}
	return nil
}

func hasSessionTicket(raw string) bool {
	for _, pair := range strings.Split(raw, ";") {
		name := strings.TrimSpace(pair)
		if index := strings.IndexByte(name, '='); index >= 0 {
			name = name[:index]
		}
		name = strings.TrimSpace(name)
		for _, ticket := range sessionTickets {
			if strings.HasPrefix(name, ticket) {
				return true
			}
		}
	}
	return false
}

// CheckAccount asks Kuaishou who this cookie belongs to.
//
// WhoAmI tries the live site and then www, so it only fails when neither accepts
// the credential. That makes a login error here a genuine "paste a new cookie"
// signal rather than a missing-ticket hint.
func (p AccountProbe) CheckAccount(ctx context.Context, id string, platform site.Platform) (accounts.Identity, accounts.Status, int64, error) {
	if platform != site.Kuaishou {
		return accounts.Identity{}, accounts.Error, 0, errors.New("这份 Cookie 属于其他平台")
	}
	lease, err := p.Sessions.Acquire(ctx, id)
	if err != nil {
		return accounts.Identity{}, accounts.Error, 0, err
	}
	defer lease.Release()
	me, err := lease.Client.WhoAmI(lease.Context)
	if err != nil {
		if errors.Is(context.Cause(lease.Context), accounts.ErrChanged) {
			return accounts.Identity{}, accounts.Error, lease.Version, accounts.ErrChanged
		}
		switch {
		case errors.Is(err, kuaishou.ErrLoginRequired):
			return accounts.Identity{}, accounts.Expired, lease.Version,
				errors.New("快手会话已失效：直播站和 www 都没有接受这份 Cookie，请重新登录后复制")
		case kuaishou.IsRiskControl(err):
			return accounts.Identity{}, accounts.Restricted, lease.Version,
				errors.New("快手要求先完成人机验证，请在浏览器里处理后再校验")
		case kuaishou.IsRateLimited(err):
			return accounts.Identity{}, accounts.Error, lease.Version,
				errors.New("请求过快，请稍后再校验")
		}
		return accounts.Identity{}, accounts.Error, lease.Version,
			errors.New("账号校验失败，请检查网络或更新 Cookie")
	}
	return accounts.Identity{UserID: me.ID, Nickname: me.Name, AvatarURL: me.Avatar}, accounts.Valid, lease.Version, nil
}

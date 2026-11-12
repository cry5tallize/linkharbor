package douyin

import (
	"context"
	"errors"
	"strconv"
	"strings"

	"github.com/cry5tallize/linkharbor/internal/modules/accounts"
	"github.com/cry5tallize/linkharbor/internal/modules/notes"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
	dysdk "github.com/cry5tallize/linkharbor/internal/platform/douyin"
)

type AccountProbe struct{ Sessions *Sessions }

func (AccountProbe) CheckCookie(platform site.Platform, raw string) error {
	if platform != site.Douyin {
		return errors.New("这个账号不属于抖音")
	}
	if strings.TrimSpace(raw) == "" || strings.ContainsAny(raw, "\r\n") || len(raw) > 64<<10 {
		return errors.New("请输入单行完整抖音 Cookie（不超过 64 KiB）")
	}
	cookies := dysdk.ParseCookies(raw)
	if cookies.Get("sessionid") == "" && cookies.Get("sessionid_ss") == "" {
		return errors.New("Cookie 缺少抖音登录会话 sessionid，请登录 www.douyin.com 后复制")
	}
	if cookies.Get("UIFID") == "" {
		return errors.New("Cookie 缺少 UIFID，请复制抖音接口请求头中的完整 Cookie")
	}
	return nil
}

func (p AccountProbe) CheckAccount(ctx context.Context, id string, platform site.Platform) (accounts.Identity, accounts.Status, int64, error) {
	if platform != site.Douyin {
		return accounts.Identity{}, accounts.Error, 0, errors.New("这个账号不属于抖音")
	}
	l, err := p.Sessions.Acquire(ctx, id)
	if err != nil {
		return accounts.Identity{}, accounts.Error, 0, requestFailure(ctx, err)
	}
	defer l.Release()
	done, err := l.Request()
	if err != nil {
		return accounts.Identity{}, accounts.Error, l.Version, requestFailure(l.Context, err)
	}
	defer done()
	identity := accounts.Identity{}
	me, err := l.Client.GetMyUIDRaw(l.Context)
	var numeric struct {
		UID  dysdk.FlexString `json:"user_uid"`
		Code dysdk.FlexInt64  `json:"status_code"`
	}
	var uid int64
	if err == nil {
		if me.JSON(&numeric) != nil {
			err = &notes.Failure{Kind: notes.ErrorResponse, Message: "抖音账号响应格式异常"}
		} else {
			err = responseFailure(me.StatusCode, int64(numeric.Code))
		}
	}
	if err == nil {
		uid, err = strconv.ParseInt(numeric.UID.String(), 10, 64)
		if err != nil || uid <= 0 {
			err = &notes.Failure{Kind: notes.ErrorResponse, Message: "抖音没有返回有效的账号身份"}
		}
	}
	if err == nil {
		var sec string
		sec, err = l.Client.GetMySecUID(l.Context)
		if err == nil && !site.ValidDouyinUserID(sec) {
			err = errors.New("invalid sec_uid")
		}
		if err == nil {
			var profile dysdk.UserProfile
			profile, err = l.Client.GetUserInfo(l.Context, site.DouyinUserURL(sec))
			if err == nil {
				err = responseFailure(200, int64(profile.StatusCode))
			}
			if err == nil && (profile.User == nil || profile.User.SecUID != sec || profile.User.UID.String() != "" && profile.User.UID.String() != strconv.FormatInt(uid, 10)) {
				err = errors.New("identity mismatch")
			}
			if err == nil {
				identity = accounts.Identity{UserID: sec, Nickname: profile.User.Nickname, AvatarURL: firstImage(profile.User.AvatarLarger, profile.User.AvatarMedium, profile.User.AvatarThumb)}
			}
		}
	}
	if err != nil {
		failure := requestFailure(l.Context, err)
		status := accounts.Error
		if failure.Kind == notes.ErrorUnauthorized {
			status = accounts.Expired
		}
		if failure.Kind == notes.ErrorRestricted {
			status = accounts.Restricted
		}
		if errors.Is(context.Cause(l.Context), accounts.ErrChanged) {
			return identity, status, l.Version, accounts.ErrChanged
		}
		return identity, status, l.Version, failure
	}
	if err = l.Context.Err(); err != nil {
		return accounts.Identity{}, accounts.Error, l.Version, requestFailure(l.Context, err)
	}
	return identity, accounts.Valid, l.Version, nil
}

package douyin

import (
	"context"
	"errors"

	"github.com/cry5tallize/linkharbor/internal/modules/accounts"
	"github.com/cry5tallize/linkharbor/internal/modules/notes"
	dysdk "github.com/cry5tallize/linkharbor/internal/platform/douyin"
)

func requestFailure(ctx context.Context, err error) *notes.Failure {
	if errors.Is(context.Cause(ctx), accounts.ErrChanged) {
		return &notes.Failure{Kind: notes.ErrorAccount, Message: "账号配置已变更，请重新操作"}
	}
	var failure *notes.Failure
	if errors.As(err, &failure) {
		return failure
	}
	if errors.Is(err, accounts.ErrChanged) || errors.Is(err, accounts.ErrDisabled) || errors.Is(err, accounts.ErrNotFound) {
		return &notes.Failure{Kind: notes.ErrorAccount, Message: "抖音账号不可用，请更新或启用账号"}
	}
	if errors.Is(err, context.Canceled) {
		return &notes.Failure{Kind: notes.ErrorCanceled, Message: "请求已取消"}
	}
	if errors.Is(err, dysdk.ErrMetadataLimit) {
		return &notes.Failure{Kind: notes.ErrorResponse, Message: "抖音响应超过 16 MiB 上限"}
	}
	var status *dysdk.StatusError
	if errors.As(err, &status) {
		if f := responseFailure(status.StatusCode, 0); f != nil {
			return f.(*notes.Failure)
		}
	}
	var risk *dysdk.RiskError
	if errors.As(err, &risk) {
		if risk.Kind == "bdturing" || risk.Kind == "passport_verify" || risk.Kind == "challenge" {
			return &notes.Failure{Kind: notes.ErrorRestricted, Message: "抖音需要验证，请在浏览器完成验证后重试"}
		}
		return &notes.Failure{Kind: notes.ErrorResponse, Message: "抖音返回空响应或非 JSON，请检查会话与访问状态"}
	}
	return &notes.Failure{Kind: notes.ErrorNetwork, Message: "抖音请求失败，请检查网络后重试", Retryable: true}
}

func responseFailure(status int, code int64) error {
	switch {
	case status == 429:
		return &notes.Failure{Kind: notes.ErrorRateLimited, HTTPStatus: status, Message: "抖音请求过快，请稍后重试"}
	case status == 401:
		return &notes.Failure{Kind: notes.ErrorUnauthorized, HTTPStatus: status, Message: "抖音登录会话失效，请更新 Cookie"}
	case status == 403:
		return &notes.Failure{Kind: notes.ErrorRestricted, HTTPStatus: status, Message: "抖音拒绝访问，请在浏览器检查验证状态"}
	case status < 200 || status >= 300:
		return &notes.Failure{Kind: notes.ErrorNetwork, HTTPStatus: status, Message: "抖音服务器返回异常状态", Retryable: status >= 500}
	case code != 0:
		return &notes.Failure{Kind: notes.ErrorResponse, UpstreamCode: code, Message: "抖音接口未成功返回数据，请检查访问权限或会话"}
	}
	return nil
}

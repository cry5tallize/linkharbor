package ks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/cry5tallize/xhs_spider_desktop/internal/content"
	"github.com/cry5tallize/xhs_spider_desktop/internal/ks/kuaishou"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/accounts"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/notes"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
)

// NoteFetcher fetches single works.
//
// Link parsing and short-link expansion happen before this point: the router
// resolves what the user pasted and Expander follows a share link, so this
// fetcher receives a resolved reference — a photo ID, plus the author's eid when
// the link named it.
type NoteFetcher struct{ Sessions *Sessions }

// FetchWork fetches one work and converts it into the canonical note payload.
//
// Source selection and raw response retention belong to the client. This
// adapter maps the selected work, fallback explanation and final error into
// the application's snapshot and failure models.
func (f NoteFetcher) FetchWork(ctx context.Context, account string, ref kuaishou.WorkRef) (notes.Payload, error) {
	if !ref.Resolved() {
		return notes.Payload{}, &notes.Failure{Kind: notes.ErrorResponse, Message: "这条快手链接还没有解析成作品 ID"}
	}
	lease, err := f.Sessions.Acquire(ctx, account)
	if err != nil {
		return notes.Payload{}, &notes.Failure{Kind: notes.ErrorAccount, Message: "账号不可用，请检查 Cookie 或启用状态"}
	}
	defer lease.Release()

	result, err := lease.Client.FetchWorkWithRaw(lease.Context, ref)
	if err != nil {
		return notes.Payload{}, requestFailure(lease.Context, err)
	}
	warnings := []string{}
	if result.FallbackCause != nil {
		warnings = append(warnings, fallbackNote(result.FallbackCause))
	}
	return payload(result.Work, result.Raw, warnings, account, lease.Version)
}

// fallbackNote explains in the snapshot why a second endpoint was asked.
func fallbackNote(err error) string {
	switch {
	case errors.Is(err, kuaishou.ErrWorkUnavailable):
		return "www 详情接口不服务该作品（多为图集），已改用直播站单作品接口"
	case errors.Is(err, kuaishou.ErrLoginRequired):
		return "www 详情接口需要登录会话，已改用直播站单作品接口"
	}
	return "www 详情接口没有返回该作品，已改用直播站单作品接口"
}

// FetchNote satisfies the note module's fetcher shape. A Kuaishou reference
// carries no access token, so only the IDs are meaningful.
func (f NoteFetcher) FetchNote(ctx context.Context, account string, platform site.Platform, ref content.NoteRef) (notes.Payload, error) {
	if platform != site.Kuaishou {
		return notes.Payload{}, &notes.Failure{Kind: notes.ErrorAccount, Message: "这个账号不属于快手"}
	}
	return f.FetchWork(ctx, account, kuaishou.WorkRef{ID: ref.ID, EID: ref.EID})
}

// payload converts the work and attaches the bytes the snapshot stores.
func payload(work *kuaishou.Work, raw []byte, warnings []string, account string, version int64) (notes.Payload, error) {
	note, converted, err := Note(work)
	if err != nil {
		// ErrNoMedia is a content answer, not a bug: say so in the user's words
		// instead of leaking the package prefix.
		if errors.Is(err, ErrNoMedia) {
			return notes.Payload{}, &notes.Failure{Kind: notes.ErrorResponse, Message: "这个快手作品没有可下载的媒体"}
		}
		return notes.Payload{}, &notes.Failure{Kind: notes.ErrorResponse, Message: err.Error()}
	}
	return notes.Payload{
		Note:              note,
		Raw:               json.RawMessage(raw),
		Warnings:          append(warnings, converted...),
		AccountID:         account,
		CredentialVersion: version,
	}, nil
}

// requestFailure maps a transport or business error onto the application's
// failure taxonomy.
//
// The distinction that matters most: 109 means "this endpoint needs a www
// session", not "the cookie expired". Reporting it as an invalid credential
// would send the user to replace a credential that still works everywhere else.
func requestFailure(ctx context.Context, err error) *notes.Failure {
	if errors.Is(context.Cause(ctx), accounts.ErrChanged) {
		return &notes.Failure{Kind: notes.ErrorAccount, Message: "账号配置已变更，请重新解析"}
	}
	switch {
	case errors.Is(err, context.Canceled):
		return &notes.Failure{Kind: notes.ErrorCanceled, Message: "请求已取消"}
	case errors.Is(err, context.DeadlineExceeded):
		return &notes.Failure{Kind: notes.ErrorNetwork, Message: "请求超时，请重试", Retryable: true}
	case errors.Is(err, kuaishou.ErrWorkUnavailable):
		return &notes.Failure{Kind: notes.ErrorResponse, Message: "快手没有为这个作品返回可解析的内容"}
	case errors.Is(err, kuaishou.ErrWorkAuthorRequired):
		// The live endpoint compares the author with the request, so this is not
		// a transient "try again" answer: the link has to name the author.
		return &notes.Failure{Kind: notes.ErrorResponse, Message: "这个快手作品是图集，需要带作者的作品链接：请粘贴 https://live.kuaishou.com/u/<作者ID>/<作品ID> 形式的完整链接后重试"}
	case errors.Is(err, kuaishou.ErrLoginRequired):
		return &notes.Failure{Kind: notes.ErrorAccount, Message: "这个快手接口需要 www 会话：请在 www.kuaishou.com 登录后复制完整 Cookie"}
	case kuaishou.IsRiskControl(err):
		return &notes.Failure{Kind: notes.ErrorRestricted, Message: "快手要求先完成人机验证，请在浏览器里处理后再试"}
	case kuaishou.IsRateLimited(err):
		return &notes.Failure{Kind: notes.ErrorRateLimited, Message: "请求过快，作业已暂停", Retryable: true}
	}
	var status *kuaishou.StatusError
	if errors.As(err, &status) {
		return &notes.Failure{Kind: notes.ErrorResponse, HTTPStatus: status.StatusCode, Message: fmt.Sprintf("快手返回 HTTP %d", status.StatusCode)}
	}
	return &notes.Failure{Kind: notes.ErrorNetwork, Message: "请求失败，请检查网络后重试", Retryable: true}
}

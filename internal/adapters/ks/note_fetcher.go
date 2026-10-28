package ks

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/cry5tallize/xhs_spider_desktop/internal/ks/kuaishou"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/accounts"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/notes"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
	"github.com/cry5tallize/xhs_spider_desktop/internal/xhsapi"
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
// The raw upstream body is kept verbatim: unlike the library's FetchWork, this
// path needs the bytes for the snapshot, so it repeats the same two-step
// decision instead of calling the wrapper.
//
// Order: www detail first, because it carries the manifest, bitrate metadata
// and caption. Kuaishou answers an image set there with status 1040 and an
// empty node, and only the live-site endpoint serves image sets — so falling
// back costs one extra request on those works. That endpoint matches the author
// against the request, so ref.EID has to be the work's author; without it an
// image set fails as ErrWorkAuthorRequired and no other endpoint can help.
func (f NoteFetcher) FetchWork(ctx context.Context, account string, ref kuaishou.WorkRef) (notes.Payload, error) {
	if !ref.Resolved() {
		return notes.Payload{}, &notes.Failure{Kind: notes.ErrorResponse, Message: "这条快手链接还没有解析成作品 ID"}
	}
	lease, err := f.Sessions.Acquire(ctx, account)
	if err != nil {
		return notes.Payload{}, &notes.Failure{Kind: notes.ErrorAccount, Message: "账号不可用，请检查 Cookie 或启用状态"}
	}
	defer lease.Release()

	warnings := []string{}
	body, err := lease.Client.WorkDetailRaw(lease.Context, ref.ID)
	var work *kuaishou.Work
	if err == nil {
		work, err = kuaishou.ParseWorkDetail(body, ref.ID)
	}
	if err == nil {
		return payload(work, body, warnings, account, lease.Version)
	}
	if !worthTryingLive(err) {
		return notes.Payload{}, requestFailure(lease.Context, err)
	}

	warnings = append(warnings, fallbackNote(err))
	body, err = lease.Client.LiveWorkRaw(lease.Context, ref.ID, ref.EID)
	if err != nil {
		return notes.Payload{}, requestFailure(lease.Context, err)
	}
	work, err = kuaishou.ParseLiveWork(body, ref.ID)
	if err != nil {
		return notes.Payload{}, requestFailure(lease.Context, err)
	}
	return payload(work, body, warnings, account, lease.Version)
}

// worthTryingLive reports whether a www failure justifies asking the live site.
//
// The library makes the same decision under the same name. It cannot be reused
// here because the snapshot needs the bytes the chosen endpoint sent, so this
// fetcher repeats the choice: any "this endpoint has nothing to say" answer is
// worth a second endpoint — a www session problem says nothing about the live
// session — while a challenge or a cancelled request is not.
func worthTryingLive(err error) bool {
	switch {
	case err == nil:
		return false
	case kuaishou.IsRiskControl(err):
		return false
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return false
	}
	return true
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
func (f NoteFetcher) FetchNote(ctx context.Context, account string, platform site.Platform, ref xhsapi.NoteRef) (notes.Payload, error) {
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

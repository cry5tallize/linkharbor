package douyin

import (
	"context"
	"encoding/json"

	"github.com/cry5tallize/linkharbor/internal/content"
	"github.com/cry5tallize/linkharbor/internal/modules/notes"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
	dysdk "github.com/cry5tallize/linkharbor/internal/platform/douyin"
)

func (s *Sessions) begin(ctx context.Context, platform site.Platform, account string, version int64) (*Lease, func(), error) {
	if platform != site.Douyin {
		return nil, nil, &notes.Failure{Kind: notes.ErrorAccount, Message: "这个账号不属于抖音"}
	}
	l, err := s.Acquire(ctx, account)
	if err != nil {
		return nil, nil, requestFailure(ctx, err)
	}
	if version != 0 && l.Version != version {
		l.Release()
		return nil, nil, &notes.Failure{Kind: notes.ErrorAccount, Message: "抖音账号凭据已改变，请重新操作"}
	}
	done, err := l.Request()
	if err != nil {
		failure := requestFailure(l.Context, err)
		l.Release()
		return nil, nil, failure
	}
	return l, func() { done(); l.Release() }, nil
}

type NoteFetcher struct{ Sessions *Sessions }

func (f NoteFetcher) FetchNote(ctx context.Context, account string, platform site.Platform, ref content.NoteRef) (notes.Payload, error) {
	if !site.ValidNoteIDFor(site.Douyin, ref.ID) {
		return notes.Payload{}, &notes.Failure{Kind: notes.ErrorResponse, Message: "抖音作品 ID 无效"}
	}
	l, done, err := f.Sessions.begin(ctx, platform, account, 0)
	if err != nil {
		return notes.Payload{}, err
	}
	defer done()
	response, err := l.Client.GetWorkInfoRaw(l.Context, site.DouyinWorkURL(ref.ID))
	if err != nil {
		return notes.Payload{}, requestFailure(l.Context, err)
	}
	var detail dysdk.WorkDetail
	if err = response.JSON(&detail); err != nil {
		return notes.Payload{}, &notes.Failure{Kind: notes.ErrorResponse, Message: "抖音作品响应格式异常"}
	}
	if err = responseFailure(response.StatusCode, int64(detail.StatusCode)); err != nil {
		return notes.Payload{}, err
	}
	if detail.AwemeDetail == nil || detail.AwemeDetail.AwemeID.String() != ref.ID {
		return notes.Payload{}, &notes.Failure{Kind: notes.ErrorResponse, Message: "抖音返回的作品与请求不一致"}
	}
	var envelope struct {
		Aweme json.RawMessage `json:"aweme_detail"`
	}
	_ = response.JSON(&envelope)
	n, warnings, err := Note(detail.AwemeDetail, envelope.Aweme)
	if err != nil {
		return notes.Payload{}, &notes.Failure{Kind: notes.ErrorResponse, Message: err.Error()}
	}
	if err = l.Context.Err(); err != nil {
		return notes.Payload{}, requestFailure(l.Context, err)
	}
	return notes.Payload{Platform: site.Douyin, Note: n, Raw: response.Raw, Warnings: warnings, AccountID: account, CredentialVersion: l.Version}, nil
}

package router

import (
	"context"

	dyadapter "github.com/cry5tallize/linkharbor/internal/adapters/douyin"
	"github.com/cry5tallize/linkharbor/internal/adapters/ks"
	xhsadapter "github.com/cry5tallize/linkharbor/internal/adapters/xhs"
	"github.com/cry5tallize/linkharbor/internal/content"
	"github.com/cry5tallize/linkharbor/internal/modules/notes"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
	"github.com/cry5tallize/linkharbor/internal/modules/userspace"
)

// Space dispatches the user space ports by platform.
//
// It is separate from Router because the user space has its own contract: it
// caches pages per credential and takes a profile link rather than a reference.
type Space struct {
	DY  dyadapter.SpaceFetcher
	XHS xhsadapter.UserFetcher
	KS  ks.SpaceFetcher
}

func (s Space) ResolveUser(input string) (site.Platform, content.UserRef, error) {
	return (Router{}).ResolveUser(input)
}

func (s Space) Profile(ctx context.Context, platform site.Platform, account string, version int64, id string) (content.UserProfile, error) {
	switch platform {
	case site.Douyin:
		return s.DY.Profile(ctx, platform, account, version, id)
	case site.XHS:
		return s.XHS.Profile(ctx, platform, account, version, id)
	case site.Kuaishou:
		return s.KS.Profile(ctx, platform, account, version, id)
	default:
		return content.UserProfile{}, &notes.Failure{Kind: notes.ErrorResponse, Message: "这个平台暂不支持用户空间"}
	}
}

func (s Space) Fetch(ctx context.Context, platform site.Platform, account string, version int64, ref content.UserRef, kind userspace.Kind, cursor string) (content.UserNotesPage, error) {
	switch platform {
	case site.Douyin:
		return s.DY.Fetch(ctx, platform, account, version, ref, kind, cursor)
	case site.XHS:
		return s.XHS.Fetch(ctx, platform, account, version, ref, kind, cursor)
	case site.Kuaishou:
		return s.KS.Fetch(ctx, platform, account, version, ref, kind, cursor)
	default:
		return content.UserNotesPage{}, &notes.Failure{Kind: notes.ErrorResponse, Message: "这个平台暂不支持用户空间"}
	}
}

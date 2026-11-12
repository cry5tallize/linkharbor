// Package router sends one request to the platform that owns it.
//
// Parsing and fetching are per-platform, but everything above them — jobs,
// snapshots, the library, downloads — is shared. This package is the single
// place that turns "whatever the user pasted" into "which adapter handles it",
// so no other layer has to branch on the platform.
package router

import (
	"context"
	"errors"
	"net/url"
	"strings"

	dyadapter "github.com/cry5tallize/linkharbor/internal/adapters/douyin"
	"github.com/cry5tallize/linkharbor/internal/adapters/ks"
	xhsadapter "github.com/cry5tallize/linkharbor/internal/adapters/xhs"
	"github.com/cry5tallize/linkharbor/internal/content"
	"github.com/cry5tallize/linkharbor/internal/modules/notes"
	"github.com/cry5tallize/linkharbor/internal/modules/parsing"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
	kssdk "github.com/cry5tallize/linkharbor/internal/platform/ks"
	xhssdk "github.com/cry5tallize/linkharbor/internal/platform/xhs"
)

// Router implements the note and parsing module ports.
type Router struct {
	Douyin     dyadapter.NoteFetcher
	DYAuthor   dyadapter.UserFetcher
	DYExpander *dyadapter.Expander
	XHS        xhsadapter.NoteFetcher
	XHSAuthor  *xhsadapter.CollectionFetcher
	Kuaishou   ks.NoteFetcher
	KSAuthor   ks.UserFetcher
	Expander   *ks.Expander
}

// New wires the adapters. A nil optional dependency is reported when it is used,
// not at construction.
func New(xhs xhsadapter.NoteFetcher, kuaishouFetcher ks.NoteFetcher) Router {
	return Router{XHS: xhs, Kuaishou: kuaishouFetcher}
}

// ErrUnsupported reports input that names no platform this build knows.
var ErrUnsupported = errors.New("不支持的链接")

// Resolve reports the platform and the reference its fetcher takes.
//
// It performs no network access. A short link carries no identifier, so it is
// reported here and expanded by ExpandURL before the worker resolves it again.
func (r Router) Resolve(input string) (site.Platform, content.NoteRef, error) {
	input = strings.TrimSpace(input)
	switch platform := site.Detect(input); platform {
	case site.Douyin:
		id, err := site.DouyinWorkID(input)
		return site.Douyin, content.NoteRef{ID: id}, err
	case site.Kuaishou:
		ref, err := kssdk.ParseWorkInput(input)
		if err != nil || !ref.Resolved() {
			return site.Kuaishou, content.NoteRef{}, errors.New("快手分享短链需要先展开")
		}
		return site.Kuaishou, content.NoteRef{ID: ref.ID, EID: ref.EID}, nil
	case site.XHS:
		ref, err := xhssdk.ParseNoteURL(input)
		if err != nil {
			return site.XHS, content.NoteRef{}, err
		}
		return site.XHS, ref, nil
	default:
		return site.Unknown, content.NoteRef{}, ErrUnsupported
	}
}

// ResolveNote is Resolve under the name the batch module uses.
func (r Router) ResolveNote(input string) (site.Platform, content.NoteRef, error) {
	return r.Resolve(input)
}

// ResolveUser reports the platform and user reference for an author page.
func (r Router) ResolveUser(input string) (site.Platform, content.UserRef, error) {
	input = strings.TrimSpace(input)
	switch site.Detect(input) {
	case site.Douyin:
		id, ok := site.DouyinAuthorID(input)
		if !ok {
			return site.Douyin, content.UserRef{}, errors.New("请输入完整抖音用户主页链接")
		}
		return site.Douyin, content.UserRef{ID: id}, nil
	case site.Kuaishou:
		id, ok := kuaishouAuthorID(input)
		if !ok {
			return site.Kuaishou, content.UserRef{}, errors.New("快手作者链接请用主页链接或作者 ID")
		}
		return site.Kuaishou, content.UserRef{ID: id}, nil
	case site.XHS:
		ref, err := xhssdk.ParseUserURL(input)
		if err != nil {
			return site.XHS, content.UserRef{}, err
		}
		return site.XHS, ref, nil
	default:
		return site.Unknown, content.UserRef{}, ErrUnsupported
	}
}

// kuaishouAuthorID reads the author id out of a Kuaishou profile link.
//
// The web profile lives at /profile/<eid>, and the live site opens the same
// author at /u/<eid>. A bare id is accepted too: photo ids and author ids share
// a shape, and in a user-space request the caller has already said which it is.
func kuaishouAuthorID(input string) (string, bool) {
	if kuaishouIDLike(input) {
		return input, true
	}
	parsed, err := url.Parse(input)
	if err != nil || parsed.Host == "" {
		return "", false
	}
	segments := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	// /profile/<eid> is the web profile; /u/<eid> is the live site's author page.
	// Three segments (/u/<eid>/<photoId>) is a work, which must not be mistaken
	// for the author.
	if len(segments) == 2 && (segments[0] == "profile" || segments[0] == "u") && kuaishouIDLike(segments[1]) {
		return segments[1], true
	}
	return "", false
}

// kuaishouIDLike mirrors the identifier shape the Kuaishou client accepts.
func kuaishouIDLike(value string) bool {
	if len(value) < 6 {
		return false
	}
	for _, r := range value {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

// ExpandURL follows a share link for the platform that owns it.
func (r Router) ExpandURL(ctx context.Context, platform site.Platform, input string) (string, error) {
	switch platform {
	case site.Douyin:
		if r.DYExpander == nil {
			return "", &notes.Failure{Kind: notes.ErrorResponse, Message: "抖音短链解析暂不可用"}
		}
		return r.DYExpander.Expand(ctx, input)
	case site.XHS:
		if r.XHSAuthor == nil {
			return "", &notes.Failure{Kind: notes.ErrorResponse, Message: "短链解析暂不可用"}
		}
		return r.XHSAuthor.ExpandURL(ctx, platform, input)
	case site.Kuaishou:
		if r.Expander == nil {
			return "", &notes.Failure{Kind: notes.ErrorResponse, Message: "短链解析暂不可用"}
		}
		// An author page is not a work share link and needs no expansion: the
		// same call serves the author path.
		if _, ok := kuaishouAuthorID(input); ok {
			return input, nil
		}
		expanded, err := r.Expander.Expand(ctx, input)
		if err != nil {
			return "", &notes.Failure{Kind: notes.ErrorResponse, Message: err.Error()}
		}
		return expanded, nil
	default:
		return "", &notes.Failure{Kind: notes.ErrorResponse, Message: "不支持的链接"}
	}
}

// FetchNote dispatches to the adapter for the platform the job was created for.
//
// The platform comes from the job, not from the reference, so a job cannot drift
// to the other platform between creation and execution.
func (r Router) FetchNote(ctx context.Context, account string, platform site.Platform, ref content.NoteRef) (notes.Payload, error) {
	switch platform {
	case site.Douyin:
		return r.Douyin.FetchNote(ctx, account, platform, ref)
	case site.XHS:
		return r.XHS.FetchNote(ctx, account, platform, ref)
	case site.Kuaishou:
		return r.Kuaishou.FetchNote(ctx, account, platform, ref)
	default:
		return notes.Payload{}, &notes.Failure{Kind: notes.ErrorResponse, Message: "这个平台暂不支持解析"}
	}
}

// FetchUser reads the author's identity.
func (r Router) FetchUser(ctx context.Context, account string, platform site.Platform, id string) (parsing.User, error) {
	switch platform {
	case site.Douyin:
		return r.DYAuthor.FetchUser(ctx, account, platform, id)
	case site.XHS:
		if r.XHSAuthor == nil {
			return parsing.User{}, &notes.Failure{Kind: notes.ErrorResponse, Message: "作者解析暂不可用"}
		}
		return r.XHSAuthor.FetchUser(ctx, account, platform, id)
	case site.Kuaishou:
		return r.KSAuthor.FetchUser(ctx, account, platform, id)
	default:
		return parsing.User{}, &notes.Failure{Kind: notes.ErrorResponse, Message: "这个平台暂不支持作者解析"}
	}
}

// FetchUserPage reads one page of an author's works.
func (r Router) FetchUserPage(ctx context.Context, account string, platform site.Platform, ref content.UserRef, cursor string) (parsing.UserPage, error) {
	switch platform {
	case site.Douyin:
		return r.DYAuthor.FetchUserPage(ctx, account, platform, ref, cursor)
	case site.XHS:
		if r.XHSAuthor == nil {
			return parsing.UserPage{}, &notes.Failure{Kind: notes.ErrorResponse, Message: "作者解析暂不可用"}
		}
		return r.XHSAuthor.FetchUserPage(ctx, account, platform, ref, cursor)
	case site.Kuaishou:
		return r.KSAuthor.FetchUserPage(ctx, account, platform, ref, cursor)
	default:
		return parsing.UserPage{}, &notes.Failure{Kind: notes.ErrorResponse, Message: "这个平台暂不支持作者解析"}
	}
}

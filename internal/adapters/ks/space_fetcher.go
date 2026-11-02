package ks

import (
	"context"
	"strconv"
	"strings"

	"github.com/cry5tallize/xhs_spider_desktop/internal/content"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/notes"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/userspace"
)

// SpaceFetcher serves the user space: one author's profile and their works.
//
// Kuaishou has no profile endpoint in this client, so the profile is read from
// the author embedded in the first work. That costs one listing request and
// leaves the fields the platform does not report (bio) empty, which is visible
// in the UI rather than invented here.
type SpaceFetcher struct{ Sessions *Sessions }

func (f SpaceFetcher) Profile(ctx context.Context, platform site.Platform, account string, version int64, id string) (content.UserProfile, error) {
	if platform != site.Kuaishou {
		return content.UserProfile{}, &notes.Failure{Kind: notes.ErrorAccount, Message: "这个账号不属于快手"}
	}
	lease, err := f.Sessions.Acquire(ctx, account)
	if err != nil {
		return content.UserProfile{}, &notes.Failure{Kind: notes.ErrorAccount, Message: "账号不可用，请检查 Cookie 或启用状态"}
	}
	defer lease.Release()
	if lease.Version != version {
		return content.UserProfile{}, &notes.Failure{Kind: notes.ErrorAccount, Message: "账号凭据已改变，请刷新用户空间"}
	}
	page, err := lease.Client.UserWorks(lease.Context, id, "")
	if err != nil {
		return content.UserProfile{}, requestFailure(lease.Context, err)
	}
	profile := content.UserProfile{ID: id}
	if len(page.Works) > 0 {
		author := page.Works[0].Author
		if author.ID != "" {
			profile.ID = author.ID
		}
		profile.Nickname = author.Name
		profile.AvatarURL = author.Avatar
	}
	return profile, nil
}

func (f SpaceFetcher) Fetch(ctx context.Context, platform site.Platform, account string, version int64, ref content.UserRef, kind userspace.Kind, cursor string) (content.UserNotesPage, error) {
	if platform != site.Kuaishou {
		return content.UserNotesPage{}, &notes.Failure{Kind: notes.ErrorAccount, Message: "这个账号不属于快手"}
	}
	if kind == userspace.Collected {
		return content.UserNotesPage{}, &notes.Failure{Kind: notes.ErrorResponse, Message: "快手暂不支持查看收藏列表"}
	}
	if strings.TrimSpace(ref.ID) == "" {
		return content.UserNotesPage{}, &notes.Failure{Kind: notes.ErrorResponse, Message: "作者链接里没有作者 ID"}
	}
	lease, err := f.Sessions.Acquire(ctx, account)
	if err != nil {
		return content.UserNotesPage{}, &notes.Failure{Kind: notes.ErrorAccount, Message: "账号不可用，请检查 Cookie 或启用状态"}
	}
	defer lease.Release()
	if lease.Version != version {
		return content.UserNotesPage{}, &notes.Failure{Kind: notes.ErrorAccount, Message: "账号凭据已改变，请刷新用户空间"}
	}
	page, err := lease.Client.UserWorks(lease.Context, ref.ID, cursor)
	if err != nil {
		return content.UserNotesPage{}, requestFailure(lease.Context, err)
	}
	out := content.UserNotesPage{Items: []content.SearchEntry{}, Cursor: page.Cursor, HasMore: page.HasMore, Warnings: []string{}}
	for _, work := range page.Works {
		if work.ID == "" {
			continue
		}
		card := content.SearchCard{
			ID:           work.ID,
			Title:        strings.TrimSpace(work.Caption),
			Kind:         work.Kind,
			CoverURL:     work.CoverURL,
			AuthorID:     work.Author.ID,
			AuthorName:   work.Author.Name,
			AuthorAvatar: work.Author.Avatar,
		}
		if work.LikeCount > 0 {
			card.Likes = strconv.FormatInt(int64(work.LikeCount), 10)
		}
		// Every work this page lists belongs to the author it was asked for, so
		// the reference carries that eid: a later fetch needs it for an image set.
		out.Items = append(out.Items, content.SearchEntry{Card: card, Ref: content.NoteRef{ID: work.ID, EID: ref.ID}})
	}
	if out.HasMore && (out.Cursor == "" || len(out.Items) == 0) {
		return out, &notes.Failure{Kind: notes.ErrorResponse, Message: "快手作者列表声称还有下一页但缺少条目或游标"}
	}
	return out, nil
}

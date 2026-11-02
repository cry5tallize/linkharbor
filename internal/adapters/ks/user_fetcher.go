package ks

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/cry5tallize/xhs_spider_desktop/internal/content"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/notes"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/parsing"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
)

// UserFetcher pages through one author's works.
//
// Kuaishou has no profile endpoint in this client, so the author's identity is
// read from the first work of the listing instead of being guessed: an author
// with no works stays unnamed rather than showing a placeholder name as if it
// came from the platform.
type UserFetcher struct{ Sessions *Sessions }

func (f UserFetcher) FetchUser(ctx context.Context, account string, platform site.Platform, id string) (parsing.User, error) {
	if platform != site.Kuaishou {
		return parsing.User{}, &notes.Failure{Kind: notes.ErrorAccount, Message: "这个账号不属于快手"}
	}
	lease, err := f.Sessions.Acquire(ctx, account)
	if err != nil {
		return parsing.User{}, &notes.Failure{Kind: notes.ErrorAccount, Message: "账号不可用，请检查 Cookie 或启用状态"}
	}
	defer lease.Release()
	page, err := lease.Client.UserWorks(lease.Context, id, "")
	if err != nil {
		return parsing.User{}, requestFailure(lease.Context, err)
	}
	user := parsing.User{ID: id, CredentialVersion: lease.Version}
	if len(page.Works) > 0 {
		author := page.Works[0].Author
		if author.ID != "" {
			user.ID = author.ID
		}
		user.Nickname = author.Name
		user.AvatarURL = author.Avatar
	}
	raw, err := json.Marshal(page.Works)
	if err == nil {
		user.Raw = raw
	}
	return user, nil
}

func (f UserFetcher) FetchUserPage(ctx context.Context, account string, platform site.Platform, ref content.UserRef, cursor string) (parsing.UserPage, error) {
	if platform != site.Kuaishou {
		return parsing.UserPage{}, &notes.Failure{Kind: notes.ErrorAccount, Message: "这个账号不属于快手"}
	}
	if strings.TrimSpace(ref.ID) == "" {
		return parsing.UserPage{}, &notes.Failure{Kind: notes.ErrorResponse, Message: "作者链接里没有作者 ID"}
	}
	lease, err := f.Sessions.Acquire(ctx, account)
	if err != nil {
		return parsing.UserPage{}, &notes.Failure{Kind: notes.ErrorAccount, Message: "账号不可用，请检查 Cookie 或启用状态"}
	}
	defer lease.Release()
	page, err := lease.Client.UserWorks(lease.Context, ref.ID, cursor)
	if err != nil {
		return parsing.UserPage{}, requestFailure(lease.Context, err)
	}
	out := parsing.UserPage{Cursor: page.Cursor, HasMore: page.HasMore, CredentialVersion: lease.Version, Notes: []parsing.UserNote{}}
	for _, work := range page.Works {
		if work.ID == "" {
			continue
		}
		// The listing is addressed by the author's eid, so every work it returns
		// belongs to that author. Recording it keeps the works fetchable later:
		// an image set cannot be fetched without it.
		note := parsing.UserNote{Ref: content.NoteRef{ID: work.ID, EID: ref.ID}, Title: work.Caption, RawKind: work.Kind}
		if work.CreatedAtMS > 0 {
			created := work.CreatedAtMS
			note.PublishedAtMS = &created
		}
		out.Notes = append(out.Notes, note)
	}
	// The listing claims a next page but carries nothing to continue from: stop
	// with an explicit error instead of looping on the same cursor.
	if out.HasMore && (out.Cursor == "" || len(out.Notes) == 0) {
		return out, &notes.Failure{Kind: notes.ErrorResponse, Message: "快手作者列表声称还有下一页但缺少条目或游标"}
	}
	return out, nil
}

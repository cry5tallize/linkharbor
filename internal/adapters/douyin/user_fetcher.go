package douyin

import (
	"context"
	"strconv"

	"github.com/cry5tallize/linkharbor/internal/content"
	"github.com/cry5tallize/linkharbor/internal/modules/notes"
	"github.com/cry5tallize/linkharbor/internal/modules/parsing"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
	"github.com/cry5tallize/linkharbor/internal/modules/userspace"
	dysdk "github.com/cry5tallize/linkharbor/internal/platform/douyin"
)

type UserFetcher struct{ Sessions *Sessions }
type SpaceFetcher struct{ Sessions *Sessions }

func (f UserFetcher) profile(ctx context.Context, platform site.Platform, account string, version int64, id string) (content.UserProfile, []byte, int64, error) {
	if !site.ValidDouyinUserID(id) {
		return content.UserProfile{}, nil, 0, &notes.Failure{Kind: notes.ErrorResponse, Message: "抖音用户 sec_uid 无效"}
	}
	l, done, err := f.Sessions.begin(ctx, platform, account, version)
	if err != nil {
		return content.UserProfile{}, nil, 0, err
	}
	defer done()
	response, err := l.Client.GetUserInfoRaw(l.Context, site.DouyinUserURL(id))
	if err != nil {
		return content.UserProfile{}, nil, 0, requestFailure(l.Context, err)
	}
	var profile dysdk.UserProfile
	if response.JSON(&profile) != nil {
		return content.UserProfile{}, nil, 0, &notes.Failure{Kind: notes.ErrorResponse, Message: "抖音用户资料格式异常"}
	}
	if err = responseFailure(response.StatusCode, int64(profile.StatusCode)); err != nil {
		return content.UserProfile{}, nil, 0, err
	}
	if profile.User == nil || profile.User.SecUID != id {
		return content.UserProfile{}, nil, 0, &notes.Failure{Kind: notes.ErrorResponse, Message: "抖音用户资料与请求不一致"}
	}
	if err = l.Context.Err(); err != nil {
		return content.UserProfile{}, nil, 0, requestFailure(l.Context, err)
	}
	u := profile.User
	return content.UserProfile{ID: u.SecUID, Nickname: u.Nickname, AvatarURL: firstImage(u.AvatarLarger, u.AvatarMedium, u.AvatarThumb), Description: u.Signature}, response.Raw, l.Version, nil
}

func (f UserFetcher) FetchUser(ctx context.Context, account string, platform site.Platform, id string) (parsing.User, error) {
	p, raw, version, err := f.profile(ctx, platform, account, 0, id)
	return parsing.User{ID: p.ID, Nickname: p.Nickname, AvatarURL: p.AvatarURL, Raw: raw, CredentialVersion: version}, err
}
func (f SpaceFetcher) Profile(ctx context.Context, platform site.Platform, account string, version int64, id string) (content.UserProfile, error) {
	p, _, _, err := (UserFetcher{Sessions: f.Sessions}).profile(ctx, platform, account, version, id)
	return p, err
}

func summary(a dysdk.Aweme) (content.SearchEntry, bool) {
	if !site.ValidNoteIDFor(site.Douyin, a.AwemeID.String()) || a.IsAds.Bool() {
		return content.SearchEntry{}, false
	}
	kind := "video"
	cover := ""
	if len(a.Images) > 0 {
		kind = "normal"
		cover = firstImage(&a.Images[0].Image)
	} else if a.Video != nil {
		cover = firstImage(a.Video.OriginCover, a.Video.Cover)
	} else {
		return content.SearchEntry{}, false
	}
	title := a.ItemTitle
	if title == "" {
		title = a.Desc
	}
	card := content.SearchCard{ID: a.AwemeID.String(), Title: title, Kind: kind, CoverURL: cover}
	if a.Author != nil {
		card.AuthorID = a.Author.SecUID
		card.AuthorName = a.Author.Nickname
		card.AuthorAvatar = firstImage(a.Author.AvatarThumb, a.Author.AvatarMedium)
	}
	if a.Statistics != nil {
		card.Likes = strconv.FormatInt(int64(a.Statistics.DiggCount), 10)
	}
	return content.SearchEntry{Card: card, Ref: content.NoteRef{ID: card.ID}, PublishedAtMS: millis(a.CreateTime)}, true
}

func (f UserFetcher) page(ctx context.Context, platform site.Platform, account string, version int64, ref content.UserRef, cursor string) (content.UserNotesPage, int64, error) {
	out := content.UserNotesPage{Items: []content.SearchEntry{}, Warnings: []string{}}
	if !site.ValidDouyinUserID(ref.ID) {
		return out, 0, &notes.Failure{Kind: notes.ErrorResponse, Message: "抖音用户 sec_uid 无效"}
	}
	l, done, err := f.Sessions.begin(ctx, platform, account, version)
	if err != nil {
		return out, 0, err
	}
	defer done()
	response, err := l.Client.GetUserWorksRaw(l.Context, site.DouyinUserURL(ref.ID), cursor)
	if err != nil {
		return out, 0, requestFailure(l.Context, err)
	}
	var page dysdk.UserWorksPage
	if response.JSON(&page) != nil {
		return out, 0, &notes.Failure{Kind: notes.ErrorResponse, Message: "抖音作品列表格式异常"}
	}
	if err = responseFailure(response.StatusCode, int64(page.StatusCode)); err != nil {
		return out, 0, err
	}
	if len(page.AwemeList) > 200 {
		return out, 0, &notes.Failure{Kind: notes.ErrorResponse, Message: "抖音作品列表超过单页上限"}
	}
	out.Cursor = page.MaxCursor.String()
	out.HasMore = page.HasMore == 1
	if out.HasMore && (out.Cursor == "" || out.Cursor == cursor || out.Cursor == "0") {
		return out, 0, &notes.Failure{Kind: notes.ErrorResponse, Message: "抖音作品分页游标缺失或未前进"}
	}
	seen := map[string]bool{}
	for _, a := range page.AwemeList {
		item, ok := summary(a)
		if !ok {
			out.Warnings = append(out.Warnings, "已跳过不支持的作品条目")
			continue
		}
		if seen[item.Ref.ID] {
			continue
		}
		seen[item.Ref.ID] = true
		out.Items = append(out.Items, item)
	}
	if err = l.Context.Err(); err != nil {
		return out, 0, requestFailure(l.Context, err)
	}
	return out, l.Version, nil
}
func (f UserFetcher) FetchUserPage(ctx context.Context, account string, platform site.Platform, ref content.UserRef, cursor string) (parsing.UserPage, error) {
	page, version, err := f.page(ctx, platform, account, 0, ref, cursor)
	out := parsing.UserPage{Cursor: page.Cursor, HasMore: page.HasMore, CredentialVersion: version, Notes: []parsing.UserNote{}}
	for _, i := range page.Items {
		out.Notes = append(out.Notes, parsing.UserNote{Ref: i.Ref, Title: i.Card.Title, RawKind: i.Card.Kind, PublishedAtMS: i.PublishedAtMS})
	}
	return out, err
}
func (f SpaceFetcher) Fetch(ctx context.Context, platform site.Platform, account string, version int64, ref content.UserRef, kind userspace.Kind, cursor string) (content.UserNotesPage, error) {
	if kind != userspace.Posted {
		return content.UserNotesPage{}, &notes.Failure{Kind: notes.ErrorResponse, Message: "抖音暂不支持查看收藏列表"}
	}
	p, _, err := (UserFetcher{Sessions: f.Sessions}).page(ctx, platform, account, version, ref, cursor)
	return p, err
}

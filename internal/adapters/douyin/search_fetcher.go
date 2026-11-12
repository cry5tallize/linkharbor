package douyin

import (
	"context"
	"encoding/json"
	"strconv"

	"github.com/cry5tallize/linkharbor/internal/content"
	"github.com/cry5tallize/linkharbor/internal/modules/notes"
	"github.com/cry5tallize/linkharbor/internal/modules/search"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
	dysdk "github.com/cry5tallize/linkharbor/internal/platform/douyin"
)

type SearchFetcher struct{ Sessions *Sessions }

func (f SearchFetcher) SearchID(context.Context, string, int64) (string, error) { return "", nil }
func searchOptions(o search.FetchOptions) (dysdk.SearchGeneralOptions, error) {
	sort := map[string]string{search.SortGeneral: "0", search.SortLikes: "1", search.SortLatest: "2"}[o.Sort]
	if sort == "" || o.Kind < 0 || o.Kind > 2 || o.Time < 0 || o.Time > 3 || o.Range < 0 || o.Range > 3 {
		return dysdk.SearchGeneralOptions{}, &notes.Failure{Kind: notes.ErrorResponse, Message: "抖音不支持该搜索筛选或排序"}
	}
	// Existing application Kind: 1 = video, 2 = images.
	kinds := []string{"0", "1", "2"}
	times := []string{"0", "1", "7", "180"}
	cursor := o.Cursor
	if cursor == "" {
		cursor = "0"
	}
	if _, e := strconv.ParseUint(cursor, 10, 64); e != nil {
		return dysdk.SearchGeneralOptions{}, &notes.Failure{Kind: notes.ErrorResponse, Message: "搜索游标无效"}
	}
	return dysdk.SearchGeneralOptions{SortType: sort, ContentType: kinds[o.Kind], PublishTime: times[o.Time], SearchRange: strconv.Itoa(o.Range), Offset: cursor, Count: strconv.Itoa(o.PageSize), SearchID: o.SearchID}, nil
}
func (f SearchFetcher) Fetch(ctx context.Context, account string, version int64, keyword string, o search.FetchOptions) (content.SearchNotesPage, error) {
	out := content.SearchNotesPage{Items: []content.SearchEntry{}, Warnings: []string{}}
	options, err := searchOptions(o)
	if err != nil {
		return out, err
	}
	l, done, err := f.Sessions.begin(ctx, site.Douyin, account, version)
	if err != nil {
		return out, err
	}
	defer done()
	response, err := l.Client.SearchGeneralRaw(l.Context, keyword, options)
	if err != nil {
		return out, requestFailure(l.Context, err)
	}
	var page dysdk.SearchGeneralResult
	if response.JSON(&page) != nil {
		return out, &notes.Failure{Kind: notes.ErrorResponse, Message: "抖音搜索响应格式异常"}
	}
	if err = responseFailure(response.StatusCode, int64(page.StatusCode)); err != nil {
		return out, err
	}
	if len(page.Data) > 200 {
		return out, &notes.Failure{Kind: notes.ErrorResponse, Message: "抖音搜索单页条目超过上限"}
	}
	out.HasMore = page.HasMore == 1
	out.NextCursor = strconv.FormatInt(int64(page.Cursor), 10)
	if out.HasMore && (page.Cursor <= 0 || out.NextCursor == options.Offset) {
		return out, &notes.Failure{Kind: notes.ErrorResponse, Message: "抖音搜索分页游标缺失或未前进"}
	}
	// These envelope fields are parsed separately because the SDK intentionally
	// retains log_pb as Raw. A missing identity limits continuation explicitly.
	var envelope struct {
		SearchID dysdk.FlexString `json:"search_id"`
		LogPB    struct {
			ImprID dysdk.FlexString `json:"impr_id"`
		} `json:"log_pb"`
	}
	_ = json.Unmarshal(response.Raw, &envelope)
	out.SearchID = envelope.SearchID.String()
	if out.SearchID == "" {
		out.SearchID = envelope.LogPB.ImprID.String()
	}
	if out.SearchID == "" {
		out.SearchID = o.SearchID
	}
	if out.HasMore && out.SearchID == "" {
		out.HasMore = false
		out.Warnings = append(out.Warnings, "抖音未返回搜索标识，本次仅显示已获取的结果")
	}
	seen := map[string]bool{}
	for _, card := range page.Data {
		if card.AwemeInfo == nil || card.Type != 1 {
			continue
		}
		item, ok := summary(*card.AwemeInfo)
		if !ok || seen[item.Ref.ID] {
			continue
		}
		seen[item.Ref.ID] = true
		out.Items = append(out.Items, item)
	}
	if err = l.Context.Err(); err != nil {
		return out, requestFailure(l.Context, err)
	}
	return out, nil
}

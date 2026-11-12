package douyin

import (
	"context"
	"fmt"
	"net/url"
	"strings"
)

// SearchGeneralOptions controls /aweme/v1/web/general/search/single/.
type SearchGeneralOptions struct {
	SortType       string // 0 综合, 1 最多点赞, 2 最新发布
	PublishTime    string // 0 不限, 1 一天内, 7 一周内, 180 半年内
	FilterDuration string // "", 0-1, 1-5, 5-10000
	SearchRange    string // 0 不限, 1 最近看过, 2 还未看过, 3 关注的人
	ContentType    string // 0 不限, 1 视频, 2 图文
	Offset         string
	Count          string
	SearchID       string
}

// SearchUserOptions controls /aweme/v1/web/discover/search/.
type SearchUserOptions struct {
	Offset   string
	Count    string
	Fans     string // "", 0_1k, 1k_1w, 1w_10w, 10w_100w, 100w_
	UserType string // "", common_user, enterprise_user, personal_user
}

// SearchLiveOptions controls /aweme/v1/web/live/search/.
type SearchLiveOptions struct {
	Offset string
	Count  string
}

func (o SearchGeneralOptions) normalized() SearchGeneralOptions {
	if o.SortType == "" {
		o.SortType = "0"
	}
	if o.PublishTime == "" {
		o.PublishTime = "0"
	}
	if o.ContentType == "" {
		o.ContentType = "0"
	}
	if o.Offset == "" {
		o.Offset = "0"
	}
	if o.Count == "" {
		o.Count = "15"
	}
	return o
}

func (o SearchUserOptions) normalized() SearchUserOptions {
	if o.Offset == "" {
		o.Offset = "0"
	}
	if o.Count == "" {
		o.Count = "25"
	}
	return o
}

func (o SearchLiveOptions) normalized() SearchLiveOptions {
	if o.Offset == "" {
		o.Offset = "0"
	}
	if o.Count == "" {
		o.Count = "15"
	}
	return o
}

// SearchGeneral calls /aweme/v1/web/general/search/single/ and returns the
// typed result.
func (c *Client) SearchGeneral(ctx context.Context, query string, opts SearchGeneralOptions) (SearchGeneralResult, error) {
	resp, err := c.SearchGeneralRaw(ctx, query, opts)
	if err != nil {
		return SearchGeneralResult{}, err
	}
	var out SearchGeneralResult
	if err := resp.JSON(&out); err != nil {
		return SearchGeneralResult{}, err
	}
	if out.Data == nil && out.StatusCode != 0 {
		return out, fmt.Errorf("douyin: general/search status_code=%d %s", out.StatusCode, out.StatusMsg)
	}
	return out, nil
}

// SearchGeneralRaw calls /aweme/v1/web/general/search/single/.
func (c *Client) SearchGeneralRaw(ctx context.Context, query string, opts SearchGeneralOptions) (Response, error) {
	opts = opts.normalized()
	webid, _ := c.webID(ctx)
	uifid := c.uifid()

	hasFilter := opts.SortType != "0" || opts.PublishTime != "0" ||
		opts.FilterDuration != "" || opts.SearchRange != "" || opts.ContentType != "0"
	filterSelected := fmt.Sprintf(
		`{"sort_type":"%s","publish_time":"%s","filter_duration":"%s","search_range":"%s","content_type":"%s"}`,
		opts.SortType, opts.PublishTime, opts.FilterDuration, opts.SearchRange, opts.ContentType,
	)
	isFilter := "0"
	if hasFilter {
		isFilter = "1"
	}
	needFilterSettings := "0"
	if opts.Offset == "0" {
		needFilterSettings = "1"
	}

	params := NewParams(c.fp)
	params.Add("device_platform", "webapp")
	params.Add("aid", "6383")
	params.Add("channel", "channel_pc_web")
	params.Add("search_channel", "aweme_general")
	params.Add("enable_history", "1")
	params.Add("filter_selected", filterSelected)
	params.Add("keyword", query)
	params.Add("search_source", "tab_search")
	params.Add("query_correct_type", "1")
	params.Add("is_filter_search", isFilter)
	params.Add("from_group_id", "")
	params.Add("disable_rs", "0")
	params.Add("offset", opts.Offset)
	params.Add("count", opts.Count)
	params.Add("need_filter_settings", needFilterSettings)
	params.Add("list_type", "single")
	params.Add("pc_search_top_1_params", `{"enable_ai_search_top_1":1}`)
	params.Add("search_id", opts.SearchID)
	params.WithPlatform("0", "190600", "19.6.0")
	params.WithWebID(webid)
	params.WithUIFID(uifid)
	params.WithMSToken(c.msToken(ctx))
	params.WithABogus(c.abogus, "www.douyin.com")
	params.WithVerifyFP(c.svWebID())

	referer := "https://www.douyin.com/search/" + pathQuote(query) +
		"?aid=" + uuid4() + "&type=general"
	rawURL := defaultBaseURL + "/aweme/v1/web/general/search/single/?" + params.EncodedString()
	return c.doGet(ctx, rawURL, BuildGETHeaders(c.fp, referer, uifid))
}

// SearchUser calls /aweme/v1/web/discover/search/ and returns the typed result.
func (c *Client) SearchUser(ctx context.Context, query string, opts SearchUserOptions) (SearchUserResult, error) {
	resp, err := c.SearchUserRaw(ctx, query, opts)
	if err != nil {
		return SearchUserResult{}, err
	}
	var out SearchUserResult
	if err := resp.JSON(&out); err != nil {
		return SearchUserResult{}, err
	}
	if out.UserList == nil && out.StatusCode != 0 {
		return out, fmt.Errorf("douyin: discover/search status_code=%d %s", out.StatusCode, out.StatusMsg)
	}
	return out, nil
}

// SearchUserRaw calls /aweme/v1/web/discover/search/.
func (c *Client) SearchUserRaw(ctx context.Context, query string, opts SearchUserOptions) (Response, error) {
	opts = opts.normalized()
	webid, _ := c.webID(ctx)
	uifid := c.uifid()

	hasFilter := opts.Fans != "" || opts.UserType != ""
	isFilter := "0"
	if hasFilter {
		isFilter = "1"
	}
	needFilterSettings := "0"
	if opts.Offset == "0" {
		needFilterSettings = "1"
	}

	params := NewParams(c.fp)
	params.Add("device_platform", "webapp")
	params.Add("aid", "6383")
	params.Add("channel", "channel_pc_web")
	params.Add("search_channel", "aweme_user_web")
	if hasFilter {
		params.Add("search_filter_value", fmt.Sprintf(
			`{"douyin_user_fans":["%s"],"douyin_user_type":["%s"]}`,
			opts.Fans, opts.UserType,
		))
	}
	params.Add("keyword", query)
	params.Add("search_source", "normal_search")
	params.Add("query_correct_type", "1")
	params.Add("is_filter_search", isFilter)
	params.Add("from_group_id", "")
	params.Add("disable_rs", "0")
	params.Add("offset", opts.Offset)
	params.Add("count", opts.Count)
	params.Add("need_filter_settings", needFilterSettings)
	params.Add("list_type", "single")
	params.Add("pc_search_top_1_params", `{"enable_ai_search_top_1":1}`)
	params.WithPlatform("50", "170400", "17.4.0")
	params.WithWebID(webid)
	params.WithUIFID(uifid)
	params.WithMSToken(c.msToken(ctx))
	params.WithABogus(c.abogus, "www.douyin.com")
	params.WithVerifyFP(c.svWebID())

	referer := "https://www.douyin.com/search/" + pathQuote(query) + "?type=user"
	rawURL := defaultBaseURL + "/aweme/v1/web/discover/search/?" + params.EncodedString()
	return c.doGet(ctx, rawURL, BuildGETHeaders(c.fp, referer, uifid))
}

// SearchLive calls /aweme/v1/web/live/search/ and returns the typed result.
func (c *Client) SearchLive(ctx context.Context, query string, opts SearchLiveOptions) (SearchLiveResult, error) {
	resp, err := c.SearchLiveRaw(ctx, query, opts)
	if err != nil {
		return SearchLiveResult{}, err
	}
	var out SearchLiveResult
	if err := resp.JSON(&out); err != nil {
		return SearchLiveResult{}, err
	}
	if out.Data == nil && out.StatusCode != 0 {
		return out, fmt.Errorf("douyin: live/search status_code=%d %s", out.StatusCode, out.StatusMsg)
	}
	return out, nil
}

// SearchLiveRaw calls /aweme/v1/web/live/search/.
func (c *Client) SearchLiveRaw(ctx context.Context, query string, opts SearchLiveOptions) (Response, error) {
	opts = opts.normalized()
	webid, _ := c.webID(ctx)
	uifid := c.uifid()

	needFilterSettings := "0"
	if opts.Offset == "0" {
		needFilterSettings = "1"
	}

	params := NewParams(c.fp)
	params.Add("device_platform", "webapp")
	params.Add("aid", "6383")
	params.Add("channel", "channel_pc_web")
	params.Add("search_channel", "aweme_live")
	params.Add("keyword", query)
	params.Add("search_source", "normal_search")
	params.Add("query_correct_type", "1")
	params.Add("is_filter_search", "0")
	params.Add("from_group_id", "")
	params.Add("disable_rs", "0")
	params.Add("offset", opts.Offset)
	params.Add("count", opts.Count)
	params.Add("need_filter_settings", needFilterSettings)
	params.Add("list_type", "single")
	params.Add("pc_search_top_1_params", `{"enable_ai_search_top_1":1}`)
	params.WithPlatform("0", "", "")
	params.WithWebID(webid)
	params.WithUIFID(uifid)
	params.WithMSToken(c.msToken(ctx))
	params.WithABogus(c.abogus, "www.douyin.com")
	params.WithVerifyFP(c.svWebID())

	referer := "https://www.douyin.com/search/" + pathQuote(query) +
		"?aid=" + uuid4() + "&type=live"
	rawURL := defaultBaseURL + "/aweme/v1/web/live/search/?" + params.EncodedString()
	return c.doGet(ctx, rawURL, BuildGETHeaders(c.fp, referer, uifid))
}

func pathQuote(s string) string {
	return strings.ReplaceAll(url.PathEscape(s), "%2F", "/")
}

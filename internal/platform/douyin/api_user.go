package douyin

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"time"
)

var (
	awemeIDRe = regexp.MustCompile(`/(?:video|note|slides)/(\d+)`)
	modalIDRe = regexp.MustCompile(`modal_id=(\d+)`)
)

// ParseAwemeID extracts an aweme_id from /video/, /note/, /slides/ or a
// modal_id query parameter, and returns the canonical referer.
func ParseAwemeID(rawURL string) (string, string, error) {
	m := awemeIDRe.FindStringSubmatch(rawURL)
	if m == nil {
		m = modalIDRe.FindStringSubmatch(rawURL)
	}
	if m == nil {
		return "", "", fmt.Errorf("douyin: cannot parse aweme_id from %q", rawURL)
	}
	return m[1], defaultBaseURL + "/video/" + m[1], nil
}

// SecUserIDFromURL extracts the sec_user_id from a douyin user URL.
func SecUserIDFromURL(rawURL string) string {
	part := rawURL
	if i := strings.LastIndex(part, "/"); i >= 0 {
		part = part[i+1:]
	}
	if i := strings.Index(part, "?"); i >= 0 {
		part = part[:i]
	}
	return part
}

// GetUserInfo calls /aweme/v1/web/user/profile/other/ and returns the typed
// profile.
func (c *Client) GetUserInfo(ctx context.Context, userURL string) (UserProfile, error) {
	resp, err := c.GetUserInfoRaw(ctx, userURL)
	if err != nil {
		return UserProfile{}, err
	}
	var out UserProfile
	if err := resp.JSON(&out); err != nil {
		return UserProfile{}, err
	}
	if out.User == nil {
		if out.StatusCode != 0 {
			return out, fmt.Errorf("douyin: user/profile/other status_code=%d %s", out.StatusCode, out.StatusMsg)
		}
		return UserProfile{}, missingField("user")
	}
	return out, nil
}

// GetUserInfoRaw returns the raw JSON response of profile/other.
func (c *Client) GetUserInfoRaw(ctx context.Context, userURL string) (Response, error) {
	secID := SecUserIDFromURL(userURL)
	webid, _ := c.webID(ctx)
	uifid := c.uifid()

	params := NewParams(c.fp)
	params.Add("device_platform", "webapp")
	params.Add("aid", "6383")
	params.Add("channel", "channel_pc_web")
	params.Add("publish_video_strategy_type", "2")
	params.Add("source", "channel_pc_web")
	params.Add("sec_user_id", secID)
	params.Add("personal_center_strategy", "1")
	params.Add("profile_other_record_enable", "1")
	params.Add("land_to", "1")
	params.WithPlatform("0", "", "")
	params.WithWebID(webid)
	params.WithUIFID(uifid)
	params.WithMSToken(c.msToken(ctx))
	params.WithABogus(c.abogus, "www.douyin.com")
	params.WithVerifyFP(c.svWebID())

	rawURL := defaultBaseURL + "/aweme/v1/web/user/profile/other/?" + params.EncodedString()
	headers := BuildGETHeaders(c.fp, userURL, uifid)
	return c.doGet(ctx, rawURL, headers)
}

// GetUserWorks calls /aweme/v1/web/aweme/post/ for one page and returns the
// typed page.
func (c *Client) GetUserWorks(ctx context.Context, userURL, maxCursor string) (UserWorksPage, error) {
	resp, err := c.GetUserWorksRaw(ctx, userURL, maxCursor)
	if err != nil {
		return UserWorksPage{}, err
	}
	var out UserWorksPage
	if err := resp.JSON(&out); err != nil {
		return UserWorksPage{}, err
	}
	if out.AwemeList == nil && out.StatusCode != 0 {
		return out, fmt.Errorf("douyin: aweme/post status_code=%d %s", out.StatusCode, out.StatusMsg)
	}
	return out, nil
}

// GetUserWorksRaw calls /aweme/v1/web/aweme/post/ for one page.
func (c *Client) GetUserWorksRaw(ctx context.Context, userURL, maxCursor string) (Response, error) {
	if maxCursor == "" {
		maxCursor = "0"
	}
	secID := SecUserIDFromURL(userURL)
	webid, _ := c.webID(ctx)
	uifid := c.uifid()

	params := NewParams(c.fp)
	params.Add("device_platform", "webapp")
	params.Add("aid", "6383")
	params.Add("channel", "channel_pc_web")
	params.Add("sec_user_id", secID)
	params.Add("max_cursor", maxCursor)
	params.Add("locate_query", "false")
	params.Add("show_live_replay_strategy", "1")
	if maxCursor == "0" {
		params.Add("need_time_list", "1")
	} else {
		params.Add("need_time_list", "0")
	}
	params.Add("time_list_query", "0")
	params.Add("whale_cut_token", "")
	params.Add("cut_version", "1")
	params.Add("count", "18")
	params.Add("publish_video_strategy_type", "2")
	if own := c.ownSecUIDValue(); own != "" && own == secID {
		params.Add("from_user_page", "0")
	} else {
		params.Add("from_user_page", "1")
	}
	params.Add("update_version_code", "170400")
	params.Add("pc_client_type", "1")
	params.Add("pc_libra_divert", "Windows")
	params.Add("support_h265", "1")
	params.Add("support_dash", "1")
	params.Add("cpu_core_num", c.fp.CPUCoreNum)
	params.Add("version_code", "290100")
	params.Add("version_name", "29.1.0")
	params.Add("cookie_enabled", "true")
	params.Add("screen_width", c.fp.ScreenWidth)
	params.Add("screen_height", c.fp.ScreenHeight)
	params.Add("browser_language", "zh-CN")
	params.Add("browser_platform", "Win32")
	params.Add("browser_name", c.fp.BrowserName)
	params.Add("browser_version", c.fp.BrowserVersion)
	params.Add("browser_online", "true")
	params.Add("engine_name", "Blink")
	params.Add("engine_version", c.fp.EngineVersion)
	params.Add("os_name", "Windows")
	params.Add("os_version", "10")
	params.Add("device_memory", c.fp.DeviceMemory)
	params.Add("platform", "PC")
	params.Add("downlink", "10")
	params.Add("effective_type", "4g")
	params.Add("round_trip_time", "0")
	params.WithWebID(webid)
	params.WithUIFID(uifid)
	params.WithMSToken(c.msToken(ctx))
	params.WithABogus(c.abogus, "www.douyin.com")
	params.WithVerifyFP(c.svWebID())

	rawURL := defaultBaseURL + "/aweme/v1/web/aweme/post/?" + params.String()
	signedURL := SignURL(rawURL, time.Now().Unix(), uifid)
	headers := BuildGETHeaders(c.fp, userURL, uifid)
	return c.doGet(ctx, signedURL, headers)
}

// GetUserAllWorks paginates /aweme/v1/web/aweme/post/ until has_more is false.
func (c *Client) GetUserAllWorks(ctx context.Context, userURL string) ([]Aweme, error) {
	cursor := "0"
	var all []Aweme
	pages := 0
	for {
		if err := ctx.Err(); err != nil {
			return all, err
		}
		page, err := c.GetUserWorks(ctx, userURL, cursor)
		if err != nil {
			return all, err
		}
		if page.AwemeList == nil {
			if page.StatusCode != 0 {
				return all, fmt.Errorf("douyin: aweme/post status_code=%d %s", page.StatusCode, page.StatusMsg)
			}
			break
		}
		all = append(all, page.AwemeList...)
		next := string(page.MaxCursor)
		if page.HasMore != 1 || next == "" || next == cursor {
			break
		}
		cursor = next
		pages++
		if c.cfg.MaxPages > 0 && pages >= c.cfg.MaxPages {
			break
		}
	}
	return all, nil
}

// GetUserAllWorksRaw is the schema-free variant of GetUserAllWorks.  It
// returns each aweme as json.RawMessage.
func (c *Client) GetUserAllWorksRaw(ctx context.Context, userURL string) ([]json.RawMessage, error) {
	cursor := "0"
	var all []json.RawMessage
	pages := 0
	for {
		if err := ctx.Err(); err != nil {
			return all, err
		}
		resp, err := c.GetUserWorksRaw(ctx, userURL, cursor)
		if err != nil {
			return all, err
		}
		var page struct {
			AwemeList  []json.RawMessage `json:"aweme_list"`
			MaxCursor  json.RawMessage   `json:"max_cursor"`
			HasMore    FlexInt64         `json:"has_more"`
			StatusCode FlexInt64         `json:"status_code"`
			StatusMsg  string            `json:"status_msg"`
		}
		if err := resp.JSON(&page); err != nil {
			return all, err
		}
		if page.AwemeList == nil {
			if page.StatusCode != 0 {
				return all, fmt.Errorf("douyin: aweme/post status_code=%d %s", page.StatusCode, page.StatusMsg)
			}
			break
		}
		all = append(all, page.AwemeList...)
		next := trimJSONString(page.MaxCursor)
		if page.HasMore != 1 || next == "" || next == cursor {
			break
		}
		cursor = next
		pages++
		if c.cfg.MaxPages > 0 && pages >= c.cfg.MaxPages {
			break
		}
	}
	return all, nil
}

// GetWorkInfo calls /aweme/v1/web/aweme/detail/ and returns the typed detail.
func (c *Client) GetWorkInfo(ctx context.Context, workURL string) (WorkDetail, error) {
	resp, err := c.GetWorkInfoRaw(ctx, workURL)
	if err != nil {
		return WorkDetail{}, err
	}
	var out WorkDetail
	if err := resp.JSON(&out); err != nil {
		return WorkDetail{}, err
	}
	if out.AwemeDetail == nil {
		if out.StatusCode != 0 {
			return out, fmt.Errorf("douyin: aweme/detail status_code=%d %s", out.StatusCode, out.StatusMsg)
		}
		return WorkDetail{}, missingField("aweme_detail")
	}
	return out, nil
}

// GetWorkInfoRaw calls /aweme/v1/web/aweme/detail/.
func (c *Client) GetWorkInfoRaw(ctx context.Context, workURL string) (Response, error) {
	awemeID, referer, err := ParseAwemeID(workURL)
	if err != nil {
		return Response{}, err
	}
	webid, _ := c.webID(ctx)
	uifid := c.uifid()

	params := NewParams(c.fp)
	params.Add("device_platform", "webapp")
	params.Add("aid", "6383")
	params.Add("channel", "channel_pc_web")
	params.Add("aweme_id", awemeID)
	params.Add("request_source", "600")
	params.Add("origin_type", "video_page")
	params.WithPlatform("50", "190500", "19.5.0")
	params.WithWebID(webid)
	params.WithUIFID(uifid)
	params.WithVerifyFP(c.svWebID())
	params.WithMSToken(c.msToken(ctx))
	params.WithABogus(c.abogus, "www.douyin.com")

	rawURL := defaultBaseURL + "/aweme/v1/web/aweme/detail/?" + params.String()
	signedURL := SignURL(rawURL, time.Now().Unix(), uifid)
	headers := BuildGETHeaders(c.fp, referer, uifid)
	return c.doGet(ctx, signedURL, headers)
}

func (c *Client) ownSecUIDValue() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.ownSecUID
}

package douyin

import (
	"context"
	"encoding/json"
	"fmt"
	"regexp"
	"strconv"
)

var secUIDRe = regexp.MustCompile(`\\"secUid\\":\\"(.*?)\\"`)

// GetMyUID calls /aweme/v1/web/query/user/ and returns the numeric uid.
func (c *Client) GetMyUID(ctx context.Context) (int64, error) {
	resp, err := c.GetMyUIDRaw(ctx)
	if err != nil {
		return 0, err
	}

	var data struct {
		UserUID json.RawMessage `json:"user_uid"`
	}
	if err := resp.JSON(&data); err != nil {
		return 0, err
	}
	uid, err := strconv.ParseInt(trimJSONString(data.UserUID), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("douyin: parse user_uid: %w", err)
	}
	return uid, nil
}

// GetMyUIDRaw returns the raw /aweme/v1/web/query/user/ response.
func (c *Client) GetMyUIDRaw(ctx context.Context) (Response, error) {
	webid, _ := c.webID(ctx)
	uifid := c.uifid()

	params := NewParams(c.fp)
	params.Set("publish_video_strategy_type", "2")
	params.WithPlatform("", "", "")
	params.WithUIFID(uifid)
	params.WithWebID(webid)
	params.WithVerifyFP(c.svWebID())
	params.WithABogus(c.abogus, "www.douyin.com")

	rawURL := defaultBaseURL + "/aweme/v1/web/query/user/?" + params.EncodedString()
	headers := BuildGETHeaders(c.fp, "https://www.douyin.com/", uifid)
	return c.doGet(ctx, rawURL, headers)
}

// GetMySecUID resolves the current account's sec_uid.  It tries the creator
// user-info endpoint first and falls back to the /user/self HTML page.
func (c *Client) GetMySecUID(ctx context.Context) (string, error) {
	creatorHeaders := BuildCreatorHeaders(c.fp, "https://creator.douyin.com/creator-micro/home")
	resp, err := c.doGet(ctx, "https://creator.douyin.com/web/api/media/user/info/", creatorHeaders)
	if err == nil {
		var data struct {
			User struct {
				SecUID string `json:"sec_uid"`
			} `json:"user"`
		}
		if jsonErr := resp.JSON(&data); jsonErr == nil && data.User.SecUID != "" {
			c.SetOwnSecUID(data.User.SecUID)
			return data.User.SecUID, nil
		}
	}

	htmlHeaders := BuildGETHeaders(c.fp, "https://www.douyin.com/", "")
	htmlResp, htmlErr := c.doHTTPGet(ctx, "https://www.douyin.com/user/self?from_tab_name=main", htmlHeaders)
	if htmlErr != nil {
		if err != nil {
			return "", err
		}
		return "", htmlErr
	}
	if m := secUIDRe.FindSubmatch(htmlResp.Raw); len(m) >= 2 {
		secUID := string(m[1])
		c.SetOwnSecUID(secUID)
		return secUID, nil
	}
	if err != nil {
		return "", err
	}
	return "", fmt.Errorf("douyin: sec_uid not found in creator response or /user/self HTML")
}

// GetDeviceID resolves the device webid used by www endpoints.
func (c *Client) GetDeviceID(ctx context.Context) (string, error) {
	return c.webID(ctx)
}

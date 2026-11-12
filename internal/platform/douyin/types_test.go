package douyin

import (
	"encoding/json"
	"testing"
)

func TestFlexTypes(t *testing.T) {
	var v struct {
		S FlexString  `json:"s"`
		N FlexInt64   `json:"n"`
		F FlexFloat64 `json:"f"`
		B FlexBool    `json:"b"`
	}
	if err := json.Unmarshal([]byte(`{"s":123,"n":"42","f":"1.5","b":1}`), &v); err != nil {
		t.Fatal(err)
	}
	if v.S != "123" || v.N != 42 || v.F != 1.5 || !v.B.Bool() {
		t.Fatalf("unexpected values: %+v", v)
	}

	if err := json.Unmarshal([]byte(`{"s":null,"n":"","f":null,"b":"false"}`), &v); err != nil {
		t.Fatal(err)
	}
	if v.S != "" || v.N != 0 || v.F != 0 || v.B.Bool() {
		t.Fatalf("unexpected null values: %+v", v)
	}
}

func TestUserProfileDecode(t *testing.T) {
	data := []byte(`{
		"user": {
			"uid": 123456,
			"sec_uid": "MS4wLjABAAAA",
			"unique_id": "unique",
			"nickname": "tester",
			"signature": "hello",
			"avatar_thumb": {"url_list": ["https://a/1.jpg"], "width": 100, "height": 200},
			"following_count": "12",
			"follower_count": 345,
			"total_favorited": 6789,
			"aweme_count": 10,
			"user_age": 20,
			"gender": 1,
			"ip_location": "广东",
			"is_star": 1
		},
		"status_code": 0
	}`)
	var profile UserProfile
	if err := json.Unmarshal(data, &profile); err != nil {
		t.Fatal(err)
	}
	if profile.User == nil {
		t.Fatal("user is nil")
	}
	u := profile.User
	if string(u.UID) != "123456" || u.SecUID != "MS4wLjABAAAA" || u.Nickname != "tester" {
		t.Fatalf("unexpected user: %+v", u)
	}
	if u.FollowingCount.Int64() != 12 || u.FollowerCount.Int64() != 345 || u.TotalFavorited.Int64() != 6789 {
		t.Fatalf("unexpected counts: %+v", u)
	}
	if u.AvatarThumb == nil || len(u.AvatarThumb.URLList) != 1 {
		t.Fatalf("unexpected avatar: %+v", u.AvatarThumb)
	}
	if !u.IsStar.Bool() {
		t.Fatal("is_star should be true")
	}
}

func TestUserWorksPageDecode(t *testing.T) {
	data := []byte(`{
		"aweme_list": [{
			"aweme_id": "7433523124836060416",
			"desc": "a post",
			"create_time": 1700000000,
			"aweme_type": 0,
			"statistics": {"digg_count": "10", "comment_count": 2, "collect_count": 3, "share_count": 4},
			"video": {
				"play_addr": {"url_list": ["https://v/1.mp4"]},
				"cover": {"url_list": ["https://v/cover.jpg"]},
				"duration": 15000
			},
			"text_extra": [{"hashtag_name": "test", "hashtag_id": 99, "type": 1}],
			"is_top": 1
		}],
		"max_cursor": 1700000000000,
		"min_cursor": 0,
		"has_more": 1,
		"status_code": 0
	}`)
	var page UserWorksPage
	if err := json.Unmarshal(data, &page); err != nil {
		t.Fatal(err)
	}
	if len(page.AwemeList) != 1 {
		t.Fatalf("aweme count = %d", len(page.AwemeList))
	}
	a := page.AwemeList[0]
	if string(a.AwemeID) != "7433523124836060416" || a.Desc != "a post" {
		t.Fatalf("unexpected aweme: %+v", a)
	}
	if a.Statistics == nil || a.Statistics.DiggCount.Int64() != 10 {
		t.Fatalf("unexpected statistics: %+v", a.Statistics)
	}
	if a.Video == nil || a.Video.PlayAddr == nil || a.Video.PlayAddr.URLList[0] != "https://v/1.mp4" {
		t.Fatalf("unexpected video: %+v", a.Video)
	}
	if len(a.TextExtra) != 1 || a.TextExtra[0].HashtagName != "test" || string(a.TextExtra[0].HashtagID) != "99" {
		t.Fatalf("unexpected text_extra: %+v", a.TextExtra)
	}
	if !a.IsTop.Bool() {
		t.Fatal("is_top should be true")
	}
	if string(page.MaxCursor) != "1700000000000" || page.HasMore != 1 {
		t.Fatalf("unexpected cursor: %q has_more=%d", page.MaxCursor, page.HasMore)
	}
}

func TestWorkDetailDecode(t *testing.T) {
	data := []byte(`{"aweme_detail":{"aweme_id":123,"desc":"detail"},"status_code":0}`)
	var detail WorkDetail
	if err := json.Unmarshal(data, &detail); err != nil {
		t.Fatal(err)
	}
	if detail.AwemeDetail == nil || string(detail.AwemeDetail.AwemeID) != "123" {
		t.Fatalf("unexpected detail: %+v", detail)
	}
}

func TestUserExtendedFieldsDecode(t *testing.T) {
	data := []byte(`{"user":{
		"uid":123,
		"nickname":"n",
		"mix_count":1,
		"mplatform_followers_count":2,
		"live_status":3,
		"room_id":4,
		"follow_status":5,
		"is_star":1,
		"prevent_download":true,
		"cover_url":[{"url_list":["https://c/1.jpg"]}],
		"avatar_168x168":{"url_list":["https://a/168.jpg"]}
	}}`)
	var profile UserProfile
	if err := json.Unmarshal(data, &profile); err != nil {
		t.Fatal(err)
	}
	u := profile.User
	if u == nil {
		t.Fatal("user is nil")
	}
	if string(u.UID) != "123" || string(u.RoomID) != "4" {
		t.Fatalf("uid/room_id = %q/%q", u.UID, u.RoomID)
	}
	if u.MixCount.Int64() != 1 || u.MplatformFollowersCount.Int64() != 2 || u.FollowStatus.Int64() != 5 {
		t.Fatalf("unexpected counts: %+v", u)
	}
	if !u.IsStar.Bool() || !u.PreventDownload.Bool() {
		t.Fatalf("unexpected bools: %+v", u)
	}
	if len(u.CoverURL) != 1 || u.CoverURL[0].URLList[0] != "https://c/1.jpg" {
		t.Fatalf("unexpected cover_url: %+v", u.CoverURL)
	}
	if u.Avatar168 == nil || len(u.Avatar168.URLList) != 1 {
		t.Fatalf("unexpected avatar_168x168: %+v", u.Avatar168)
	}
}

func TestAwemeDeepFieldsDecode(t *testing.T) {
	data := []byte(`{"aweme_list":[{
		"aweme_id":"7653479481608694245",
		"media_type":4,
		"duration":76949,
		"is_top":1,
		"is_ads":false,
		"statistics":{"digg_count":139393,"recommend_count":4090},
		"video":{
			"format":"dash",
			"play_addr_265":{"url_list":["https://v/265.mp4"]},
			"play_addr_h264":{"url_list":["https://v/264.mp4"]},
			"download_addr":{"url_list":["https://v/download.mp4"]},
			"bit_rate":[{"gear_name":"normal_720_0","bit_rate":1461,"play_addr":{"url_list":["https://v/720.mp4"]}}]
		},
		"music":{"id":7653479483709623075,"id_str":"7653479483709623075","title":"原声","owner_nickname":"作者"},
		"video_tag":[{"tag_id":2025,"tag_name":"剧情演绎","level":1}],
		"text_extra":[{"caption_start":0,"caption_end":5,"is_commerce":false}]
	}],"max_cursor":1700000000000,"has_more":0}`)
	var page UserWorksPage
	if err := json.Unmarshal(data, &page); err != nil {
		t.Fatal(err)
	}
	if len(page.AwemeList) != 1 {
		t.Fatalf("aweme count = %d", len(page.AwemeList))
	}
	a := page.AwemeList[0]
	if a.MediaType.Int64() != 4 || a.Duration.Int64() != 76949 || !a.IsTop.Bool() {
		t.Fatalf("unexpected aweme scalar fields: %+v", a)
	}
	if a.Statistics == nil || a.Statistics.RecommendCount.Int64() != 4090 {
		t.Fatalf("unexpected statistics: %+v", a.Statistics)
	}
	if a.Video == nil {
		t.Fatal("video is nil")
	}
	if a.Video.Format != "dash" {
		t.Fatalf("format = %q", a.Video.Format)
	}
	if a.Video.PlayAddr265 == nil || a.Video.PlayAddr265.URLList[0] != "https://v/265.mp4" {
		t.Fatalf("unexpected play_addr_265: %+v", a.Video.PlayAddr265)
	}
	if a.Video.PlayAddrH264 == nil || a.Video.PlayAddrH264.URLList[0] != "https://v/264.mp4" {
		t.Fatalf("unexpected play_addr_h264: %+v", a.Video.PlayAddrH264)
	}
	if len(a.Video.BitRate) != 1 || a.Video.BitRate[0].GearName != "normal_720_0" || a.Video.BitRate[0].PlayAddr == nil {
		t.Fatalf("unexpected bit_rate: %+v", a.Video.BitRate)
	}
	if a.Music == nil || a.Music.IDStr != "7653479483709623075" || a.Music.OwnerNickname != "作者" {
		t.Fatalf("unexpected music: %+v", a.Music)
	}
	if len(a.VideoTag) != 1 || a.VideoTag[0].TagName != "剧情演绎" || a.VideoTag[0].Level.Int64() != 1 {
		t.Fatalf("unexpected video_tag: %+v", a.VideoTag)
	}
	if len(a.TextExtra) != 1 || a.TextExtra[0].CaptionEnd.Int64() != 5 {
		t.Fatalf("unexpected text_extra: %+v", a.TextExtra)
	}
}

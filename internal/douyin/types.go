package douyin

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

// FlexString accepts either a JSON string or a JSON number and stores its
// textual form.  Douyin uses both shapes for IDs across endpoints.
type FlexString string

func (s *FlexString) UnmarshalJSON(data []byte) error {
	data = bytes.TrimSpace(data)
	if len(data) == 0 || bytes.Equal(data, []byte("null")) {
		*s = ""
		return nil
	}
	if data[0] == '"' {
		var v string
		if err := json.Unmarshal(data, &v); err != nil {
			return err
		}
		*s = FlexString(v)
		return nil
	}
	*s = FlexString(string(data))
	return nil
}

func (s FlexString) String() string { return string(s) }

// FlexInt64 accepts numbers and numeric strings.  Malformed values decode to
// zero rather than failing the whole response.
type FlexInt64 int64

func (v *FlexInt64) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" {
		*v = 0
		return nil
	}
	s = strings.TrimSpace(strings.Trim(s, `"`))
	if s == "" {
		*v = 0
		return nil
	}
	if n, err := strconv.ParseInt(s, 10, 64); err == nil {
		*v = FlexInt64(n)
		return nil
	}
	if f, err := strconv.ParseFloat(s, 64); err == nil {
		*v = FlexInt64(f)
		return nil
	}
	*v = 0
	return nil
}

func (v FlexInt64) Int64() int64 { return int64(v) }

// FlexFloat64 accepts numbers and numeric strings.
type FlexFloat64 float64

func (v *FlexFloat64) UnmarshalJSON(data []byte) error {
	s := strings.TrimSpace(string(data))
	if s == "" || s == "null" {
		*v = 0
		return nil
	}
	s = strings.TrimSpace(strings.Trim(s, `"`))
	f, err := strconv.ParseFloat(s, 64)
	if err != nil {
		*v = 0
		return nil
	}
	*v = FlexFloat64(f)
	return nil
}

func (v FlexFloat64) Float64() float64 { return float64(v) }

// FlexBool accepts true/false, 1/0 and quoted variants.
type FlexBool bool

func (b *FlexBool) UnmarshalJSON(data []byte) error {
	s := strings.Trim(strings.TrimSpace(string(data)), `"`)
	*b = FlexBool(s == "true" || s == "1")
	return nil
}

func (b FlexBool) Bool() bool { return bool(b) }

// Image is the common image/CDN object used by avatars, covers, play
// addresses and music covers.
type Image struct {
	URI      string    `json:"uri"`
	URLList  []string  `json:"url_list"`
	URLKey   string    `json:"url_key"`
	Width    FlexInt64 `json:"width"`
	Height   FlexInt64 `json:"height"`
	DataSize FlexInt64 `json:"data_size"`
	FileCS   string    `json:"file_cs"`
	FileHash string    `json:"file_hash"`
}

// ImageResolutionLogParam is the resolution metadata on an image post.
type ImageResolutionLogParam struct {
	ImagePublishHeight FlexInt64 `json:"image_publish_height"`
	ImagePublishWidth  FlexInt64 `json:"image_publish_width"`
	ImageSourceHeight  FlexInt64 `json:"image_source_height"`
	ImageSourceWidth   FlexInt64 `json:"image_source_width"`
	VideoPublishHeight FlexInt64 `json:"video_publish_height"`
	VideoPublishWidth  FlexInt64 `json:"video_publish_width"`
	VideoSourceHeight  FlexInt64 `json:"video_source_height"`
	VideoSourceWidth   FlexInt64 `json:"video_source_width"`
}

// AwemeImage is one element of aweme.images for image posts.  The first image
// of a live-photo post may also carry a Video object.
type AwemeImage struct {
	Image
	ClipType           FlexInt64               `json:"clip_type"`
	LivePhotoType      FlexInt64               `json:"live_photo_type"`
	DownloadURLList    []string                `json:"download_url_list"`
	ResolutionLogParam ImageResolutionLogParam `json:"resolution_log_param"`
	Video              *Video                  `json:"video"`
}

// ImageAlbumMusicInfo is the background-music timing block on image posts.
type ImageAlbumMusicInfo struct {
	BeginTime FlexInt64 `json:"begin_time"`
	EndTime   FlexInt64 `json:"end_time"`
	Volume    FlexInt64 `json:"volume"`
}

// ImageComment is the image-post comment hint block.
type ImageComment struct {
	CommentHighlightText string `json:"comment_highlight_text"`
}

// User is the profile object returned by profile/other and embedded in aweme
// items.  The embedded author object is a subset of this shape.
type User struct {
	UID                     FlexString      `json:"uid"`
	SecUID                  string          `json:"sec_uid"`
	UniqueID                string          `json:"unique_id"`
	ShortID                 string          `json:"short_id"`
	Nickname                string          `json:"nickname"`
	Signature               string          `json:"signature"`
	AccountCertInfo         string          `json:"account_cert_info"`
	AvatarThumb             *Image          `json:"avatar_thumb"`
	AvatarMedium            *Image          `json:"avatar_medium"`
	AvatarLarger            *Image          `json:"avatar_larger"`
	Avatar168               *Image          `json:"avatar_168x168"`
	Avatar300               *Image          `json:"avatar_300x300"`
	CoverURL                []Image         `json:"cover_url"`
	FollowingCount          FlexInt64       `json:"following_count"`
	FollowerCount           FlexInt64       `json:"follower_count"`
	TotalFavorited          FlexInt64       `json:"total_favorited"`
	AwemeCount              FlexInt64       `json:"aweme_count"`
	FavoritingCount         FlexInt64       `json:"favoriting_count"`
	MixCount                FlexInt64       `json:"mix_count"`
	SeriesCount             FlexInt64       `json:"series_count"`
	DongtaiCount            FlexInt64       `json:"dongtai_count"`
	MplatformFollowersCount FlexInt64       `json:"mplatform_followers_count"`
	MaxFollowerCount        FlexInt64       `json:"max_follower_count"`
	PublicCollectsCount     FlexInt64       `json:"public_collects_count"`
	UserAge                 FlexInt64       `json:"user_age"`
	Gender                  FlexInt64       `json:"gender"`
	IPLocation              string          `json:"ip_location"`
	City                    string          `json:"city"`
	Province                string          `json:"province"`
	Country                 string          `json:"country"`
	CustomVerify            string          `json:"custom_verify"`
	EnterpriseVerifyReason  string          `json:"enterprise_verify_reason"`
	RiskNoticeText          string          `json:"risk_notice_text"`
	LiveStatus              FlexInt64       `json:"live_status"`
	RoomID                  FlexString      `json:"room_id"`
	RoomIDStr               string          `json:"room_id_str"`
	FollowStatus            FlexInt64       `json:"follow_status"`
	FollowerStatus          FlexInt64       `json:"follower_status"`
	Status                  FlexInt64       `json:"status"`
	VerificationType        FlexInt64       `json:"verification_type"`
	Secret                  FlexInt64       `json:"secret"`
	IsStar                  FlexBool        `json:"is_star"`
	IsVerified              FlexBool        `json:"is_verified"`
	IsGovMediaVIP           FlexBool        `json:"is_gov_media_vip"`
	IsBan                   FlexBool        `json:"is_ban"`
	IsBlock                 FlexBool        `json:"is_block"`
	IsBlocked               FlexBool        `json:"is_blocked"`
	PreventDownload         FlexBool        `json:"prevent_download"`
	VersatileDisplay        string          `json:"versatile_display"`
	RoomData                string          `json:"room_data"`
	FollowerCountStr        string          `json:"follower_count_str"`
	UserTags                json.RawMessage `json:"user_tags"`
	FollowArea              json.RawMessage `json:"follow_area"`
	FollowersDetail         json.RawMessage `json:"followers_detail"`
	PlatformSyncInfo        json.RawMessage `json:"platform_sync_info"`
	IdentityLabels          json.RawMessage `json:"identity_labels"`
	TypeLabel               json.RawMessage `json:"type_label"`
	AvatarSchemaList        json.RawMessage `json:"avatar_schema_list"`
	ItemList                json.RawMessage `json:"item_list"`
	NewStoryCover           json.RawMessage `json:"new_story_cover"`
	RelativeUsers           json.RawMessage `json:"relative_users"`
	ChaList                 json.RawMessage `json:"cha_list"`
	EnableInnerLive         FlexBool        `json:"enable_inner_live"`
	RoomCover               *Image          `json:"room_cover"`
}

// UserProfile is the typed response of /aweme/v1/web/user/profile/other/.
type UserProfile struct {
	User       *User           `json:"user"`
	StatusCode FlexInt64       `json:"status_code"`
	StatusMsg  string          `json:"status_msg"`
	Extra      json.RawMessage `json:"extra"`
	LogPB      json.RawMessage `json:"log_pb"`
}

// Statistics is the engagement block of an aweme.
type Statistics struct {
	AwemeID        FlexString `json:"aweme_id"`
	DiggCount      FlexInt64  `json:"digg_count"`
	CommentCount   FlexInt64  `json:"comment_count"`
	CollectCount   FlexInt64  `json:"collect_count"`
	ShareCount     FlexInt64  `json:"share_count"`
	AdmireCount    FlexInt64  `json:"admire_count"`
	PlayCount      FlexInt64  `json:"play_count"`
	RecommendCount FlexInt64  `json:"recommend_count"`
}

// BitRate is one entry of video.bit_rate.
type BitRate struct {
	FPS         FlexInt64 `json:"FPS"`
	HDRBit      string    `json:"HDR_bit"`
	HDRType     string    `json:"HDR_type"`
	BitRate     FlexInt64 `json:"bit_rate"`
	Format      string    `json:"format"`
	GearName    string    `json:"gear_name"`
	IsByteVC1   FlexInt64 `json:"is_bytevc1"`
	IsH265      FlexInt64 `json:"is_h265"`
	PlayAddr    *Image    `json:"play_addr"`
	QualityType FlexInt64 `json:"quality_type"`
	VideoExtra  string    `json:"video_extra"`
}

// BitRateAudio is one entry of video.bit_rate_audio.
type BitRateAudio struct {
	AudioExtra   string          `json:"audio_extra"`
	AudioMeta    json.RawMessage `json:"audio_meta"`
	AudioQuality FlexInt64       `json:"audio_quality"`
}

// BigThumb is one entry of video.big_thumbs (storyboard sprites).
type BigThumb struct {
	Duration FlexFloat64 `json:"duration"`
	Fext     string      `json:"fext"`
	ImgNum   FlexInt64   `json:"img_num"`
	ImgURL   string      `json:"img_url"`
	ImgURLs  []string    `json:"img_urls"`
	ImgXLen  FlexInt64   `json:"img_x_len"`
	ImgXSize FlexInt64   `json:"img_x_size"`
	ImgYLen  FlexInt64   `json:"img_y_len"`
	ImgYSize FlexInt64   `json:"img_y_size"`
	Interval FlexFloat64 `json:"interval"`
	URI      string      `json:"uri"`
	URIs     []string    `json:"uris"`
}

// Video is the video stream/cover block of an aweme.
type Video struct {
	PlayAddr               *Image          `json:"play_addr"`
	PlayAddrH264           *Image          `json:"play_addr_h264"`
	PlayAddr265            *Image          `json:"play_addr_265"`
	PlayAddrLowBR          *Image          `json:"play_addr_lowbr"`
	DownloadAddr           *Image          `json:"download_addr"`
	DownloadSuffixLogoAddr *Image          `json:"download_suffix_logo_addr"`
	Cover                  *Image          `json:"cover"`
	CoverOriginalScale     *Image          `json:"cover_original_scale"`
	OriginCover            *Image          `json:"origin_cover"`
	DynamicCover           *Image          `json:"dynamic_cover"`
	AnimatedCover          *Image          `json:"animated_cover"`
	RawCover               *Image          `json:"raw_cover"`
	GaussianCover          *Image          `json:"gaussian_cover"`
	BitRate                []BitRate       `json:"bit_rate"`
	BitRateAudio           []BitRateAudio  `json:"bit_rate_audio"`
	BigThumbs              []BigThumb      `json:"big_thumbs"`
	Audio                  json.RawMessage `json:"audio"`
	Duration               FlexInt64       `json:"duration"`
	Width                  FlexInt64       `json:"width"`
	Height                 FlexInt64       `json:"height"`
	Ratio                  string          `json:"ratio"`
	Format                 string          `json:"format"`
	Meta                   string          `json:"meta"`
	MiscDownloadAddrs      string          `json:"misc_download_addrs"`
	VideoModel             string          `json:"video_model"`
	IsLongVideo            FlexInt64       `json:"is_long_video"`
	IsH265                 FlexInt64       `json:"is_h265"`
	IsByteVC1              FlexInt64       `json:"is_bytevc1"`
	IsSourceHDR            FlexInt64       `json:"is_source_HDR"`
	IsCallback             FlexBool        `json:"is_callback"`
	NeedSetToken           FlexBool        `json:"need_set_token"`
	HorizontalType         FlexInt64       `json:"horizontal_type"`
	CDNURLExpired          FlexInt64       `json:"cdn_url_expired"`
	HasWatermark           FlexBool        `json:"has_watermark"`
	HasDownloadSuffixLogo  FlexBool        `json:"has_download_suffix_logo_addr"`
	UseStaticCover         FlexBool        `json:"use_static_cover"`
	Tags                   json.RawMessage `json:"tags"`
}

// VideoTag is one entry of aweme.video_tag.
type VideoTag struct {
	TagID   FlexInt64 `json:"tag_id"`
	TagName string    `json:"tag_name"`
	Level   FlexInt64 `json:"level"`
}

// TextExtra describes hashtags and mentions embedded in aweme.desc.
type TextExtra struct {
	Type         FlexInt64  `json:"type"`
	HashtagName  string     `json:"hashtag_name"`
	HashtagID    FlexString `json:"hashtag_id"`
	UserID       FlexString `json:"user_id"`
	SecUID       string     `json:"sec_uid"`
	Start        FlexInt64  `json:"start"`
	End          FlexInt64  `json:"end"`
	CaptionStart FlexInt64  `json:"caption_start"`
	CaptionEnd   FlexInt64  `json:"caption_end"`
	IsCommerce   FlexBool   `json:"is_commerce"`
}

// Music is the background track block of an aweme.
type Music struct {
	ID                FlexString `json:"id"`
	IDStr             string     `json:"id_str"`
	Mid               string     `json:"mid"`
	Title             string     `json:"title"`
	Author            string     `json:"author"`
	Album             string     `json:"album"`
	Duration          FlexInt64  `json:"duration"`
	VideoDuration     FlexInt64  `json:"video_duration"`
	UserCount         FlexInt64  `json:"user_count"`
	MusicCollectCount FlexInt64  `json:"music_collect_count"`
	OwnerID           FlexString `json:"owner_id"`
	OwnerNickname     string     `json:"owner_nickname"`
	Status            FlexInt64  `json:"status"`
	PlayURL           *Image     `json:"play_url"`
	CoverLarge        *Image     `json:"cover_large"`
	CoverMedium       *Image     `json:"cover_medium"`
	CoverThumb        *Image     `json:"cover_thumb"`
	CoverHD           *Image     `json:"cover_hd"`
	AvatarLarge       *Image     `json:"avatar_large"`
	AvatarMedium      *Image     `json:"avatar_medium"`
	AvatarThumb       *Image     `json:"avatar_thumb"`
	IsOriginal        FlexBool   `json:"is_original"`
	IsOriginalSound   FlexBool   `json:"is_original_sound"`
	IsCommerceMusic   FlexBool   `json:"is_commerce_music"`
}

// Aweme is one video or image post.
type Aweme struct {
	AwemeID         FlexString      `json:"aweme_id"`
	GroupID         string          `json:"group_id"`
	SecItemID       string          `json:"sec_item_id"`
	AuthorUserID    FlexString      `json:"author_user_id"`
	Desc            string          `json:"desc"`
	ItemTitle       string          `json:"item_title"`
	PreviewTitle    string          `json:"preview_title"`
	Caption         string          `json:"caption"`
	ShareURL        string          `json:"share_url"`
	Region          string          `json:"region"`
	CreateTime      FlexInt64       `json:"create_time"`
	AwemeType       FlexInt64       `json:"aweme_type"`
	MediaType       FlexInt64       `json:"media_type"`
	Duration        FlexInt64       `json:"duration"`
	Author          *User           `json:"author"`
	Music           *Music          `json:"music"`
	Statistics      *Statistics     `json:"statistics"`
	Video           *Video          `json:"video"`
	Images          []AwemeImage    `json:"images"`
	TextExtra       []TextExtra     `json:"text_extra"`
	VideoTag        []VideoTag      `json:"video_tag"`
	RawData         string          `json:"rawdata"`
	SearchExtra     json.RawMessage `json:"search_extra"`
	IsTop           FlexBool        `json:"is_top"`
	IsAds           FlexBool        `json:"is_ads"`
	IsStory         FlexInt64       `json:"is_story"`
	IsNewTextMode   FlexInt64       `json:"is_new_text_mode"`
	IsImageBeat     FlexBool        `json:"is_image_beat"`
	IsAIGCMedia     FlexBool        `json:"is_aigc_media"`
	IsSharePost     FlexBool        `json:"is_share_post"`
	IsLifeItem      FlexBool        `json:"is_life_item"`
	PreventDownload FlexBool        `json:"prevent_download"`
	UserDigged      FlexInt64       `json:"user_digged"`
	Original        FlexInt64       `json:"original"`
	RoomPaidType    FlexInt64       `json:"room_paid_type"`

	// Image-post specific blocks (aweme_type=68 / media_type=42).
	ImageAlbumMusicInfo *ImageAlbumMusicInfo `json:"image_album_music_info"`
	ImageComment        *ImageComment        `json:"image_comment"`
	ImageCropCtrl       FlexInt64            `json:"image_crop_ctrl"`
	ImageInfos          json.RawMessage      `json:"image_infos"`
	ImageList           json.RawMessage      `json:"image_list"`
	OriginalImages      json.RawMessage      `json:"original_images"`
	ImgBitrate          json.RawMessage      `json:"img_bitrate"`
	VideoText           json.RawMessage      `json:"video_text"`

	StatusCode FlexInt64 `json:"status_code"`
}

// UserWorksPage is one page of /aweme/v1/web/aweme/post/.
type UserWorksPage struct {
	AwemeList          []Aweme         `json:"aweme_list"`
	MaxCursor          FlexString      `json:"max_cursor"`
	MinCursor          FlexString      `json:"min_cursor"`
	HasMore            FlexInt64       `json:"has_more"`
	RequestItemCursor  FlexString      `json:"request_item_cursor"`
	PostSerial         FlexString      `json:"post_serial"`
	ReplaceSeriesCover FlexInt64       `json:"replace_series_cover"`
	TimeList           json.RawMessage `json:"time_list"`
	StatusCode         FlexInt64       `json:"status_code"`
	StatusMsg          string          `json:"status_msg"`
	LogPB              json.RawMessage `json:"log_pb"`
}

// WorkDetail is the typed response of /aweme/v1/web/aweme/detail/.
type WorkDetail struct {
	AwemeDetail  *Aweme          `json:"aweme_detail"`
	StatusCode   FlexInt64       `json:"status_code"`
	StatusMsg    string          `json:"status_msg"`
	FilterDetail json.RawMessage `json:"filter_detail"`
	LogPB        json.RawMessage `json:"log_pb"`
}

// GuideSearchWord is one suggestion in guide_search_words.
type GuideSearchWord struct {
	ID           FlexString      `json:"id"`
	Word         string          `json:"word"`
	Type         string          `json:"type"`
	QueryID      FlexString      `json:"query_id"`
	AttachedText json.RawMessage `json:"attached_text"`
}

// SearchCardInfo is the card position metadata on a general search item.
type SearchCardInfo struct {
	Pos         FlexInt64 `json:"pos"`
	FirstPos    FlexInt64 `json:"first_pos"`
	Index       FlexInt64 `json:"index"`
	Fingerprint string    `json:"fingerprint"`
}

// RelatedWord is one entry of a related-word card.
type RelatedWord struct {
	RelatedWord string          `json:"related_word"`
	WordRecord  json.RawMessage `json:"word_record"`
	RelatedImg  string          `json:"related_img"`
	RandNum     FlexInt64       `json:"rand_num"`
}

// SearchMusicCard is the type=22 aladdin_music card.
type SearchMusicCard struct {
	Title      string             `json:"title"`
	Background json.RawMessage    `json:"background"`
	MusicList  []SearchMusicGroup `json:"music_list"`
	DocID      FlexString         `json:"doc_id"`
}

// SearchMusicGroup is one chart group inside a SearchMusicCard.
type SearchMusicGroup struct {
	Name       string       `json:"name"`
	Music      []Music      `json:"music"`
	MoreURL    string       `json:"more_url"`
	IsSelected FlexBool     `json:"is_selected"`
	MusicIDs   []FlexString `json:"music_ids"`
}

// SearchGeneralResult is the typed response of general/search/single.
type SearchGeneralResult struct {
	Data               []SearchGeneralItem `json:"data"`
	Cursor             FlexInt64           `json:"cursor"`
	HasMore            FlexInt64           `json:"has_more"`
	QC                 string              `json:"qc"`
	ADInfo             json.RawMessage     `json:"ad_info"`
	Extra              json.RawMessage     `json:"extra"`
	LogPB              json.RawMessage     `json:"log_pb"`
	GuideSearchWords   []GuideSearchWord   `json:"guide_search_words"`
	GlobalDoodleConfig json.RawMessage     `json:"global_doodle_config"`
	PollingTime        FlexInt64           `json:"polling_time"`
	TimeCost           json.RawMessage     `json:"time_cost"`
	MultiColumnsInfo   json.RawMessage     `json:"multi_columns_info"`
	DouyinAISearchInfo json.RawMessage     `json:"douyin_ai_search_info"`
	MaokaiExtra        json.RawMessage     `json:"maokai_extra"`
	Path               string              `json:"path"`
	MockRecallPath     string              `json:"mock_recall_path"`
	StatusCode         FlexInt64           `json:"status_code"`
	StatusMsg          string              `json:"status_msg"`
}

// SearchGeneralItem is one item of the general search data array.  The real
// payload mixes video cards (type=1), user cards (type=4), related-word cards
// (type=6) and music cards (type=22).
type SearchGeneralItem struct {
	Type             FlexInt64        `json:"type"`
	DocType          FlexInt64        `json:"doc_type"`
	ProviderDocID    FlexString       `json:"provider_doc_id"`
	ProviderDocIDStr string           `json:"provider_doc_id_str"`
	CardUniqueName   string           `json:"card_unique_name"`
	CardType         FlexInt64        `json:"card_type"`
	CardStyleType    FlexInt64        `json:"card_style_type"`
	CardID           string           `json:"card_id"`
	ALASrc           string           `json:"ala_src"`
	AwemeInfo        *Aweme           `json:"aweme_info"`
	UserInfo         *User            `json:"user_info"`
	UserList         []SearchUserItem `json:"user_list"`
	Music            *SearchMusicCard `json:"music"`
	LiveInfo         json.RawMessage  `json:"live_info"`
	CommonAladdin    json.RawMessage  `json:"common_aladdin"`
	CardInfo         *SearchCardInfo  `json:"card_info"`
	CardTypeID       json.RawMessage  `json:"card_type_id"`
	Data             json.RawMessage  `json:"data"`
	RelatedWordList  []RelatedWord    `json:"related_word_list"`
	LynxInfo         json.RawMessage  `json:"lynx_info"`
	DebugData        json.RawMessage  `json:"debug_data"`
	LogData          json.RawMessage  `json:"log_data"`
	FP               string           `json:"fp"`
	SendBack         string           `json:"send_back"`
	AwemeList        json.RawMessage  `json:"aweme_list"`
	MusicInfoList    json.RawMessage  `json:"music_info_list"`
	ShowTab          json.RawMessage  `json:"show_tab"`
}

// SearchUserResult is the typed response of discover/search.
type SearchUserResult struct {
	Type               FlexInt64        `json:"type"`
	UserList           []SearchUserItem `json:"user_list"`
	ChallengeList      json.RawMessage  `json:"challenge_list"`
	MusicList          json.RawMessage  `json:"music_list"`
	Cursor             FlexInt64        `json:"cursor"`
	HasMore            FlexInt64        `json:"has_more"`
	QC                 string           `json:"qc"`
	MyselfUserID       FlexString       `json:"myself_user_id"`
	RID                string           `json:"rid"`
	StatusCode         FlexInt64        `json:"status_code"`
	StatusMsg          string           `json:"status_msg"`
	LogPB              json.RawMessage  `json:"log_pb"`
	Extra              json.RawMessage  `json:"extra"`
	InputKeyword       string           `json:"input_keyword"`
	GlobalDoodleConfig json.RawMessage  `json:"global_doodle_config"`
	Path               string           `json:"path"`
	MockRecallPath     string           `json:"mock_recall_path"`
}

// SearchUserItem is one entry of user_list.
type SearchUserItem struct {
	UserInfo        *User           `json:"user_info"`
	Position        FlexInt64       `json:"position"`
	UniqidPosition  json.RawMessage `json:"uniqid_position"`
	Effects         json.RawMessage `json:"effects"`
	Musics          json.RawMessage `json:"musics"`
	Items           json.RawMessage `json:"items"`
	MixList         json.RawMessage `json:"mix_list"`
	Challenges      json.RawMessage `json:"challenges"`
	ProductInfo     json.RawMessage `json:"product_info"`
	ProductList     json.RawMessage `json:"product_list"`
	IsRedUniqueID   FlexBool        `json:"is_red_uniqueid"`
	Baikes          json.RawMessage `json:"baikes"`
	UserSubLightApp json.RawMessage `json:"userSubLightApp"`
	ShopProductInfo json.RawMessage `json:"shop_product_info"`
	UserServiceInfo json.RawMessage `json:"user_service_info"`
	Fandoms         json.RawMessage `json:"fandoms"`
}

// SearchLiveResult is the typed response of live/search.
type SearchLiveResult struct {
	Data               []SearchLiveItem `json:"data"`
	Cursor             FlexInt64        `json:"cursor"`
	HasMore            FlexInt64        `json:"has_more"`
	GuideSearchWords   json.RawMessage  `json:"guide_search_words"`
	Extra              json.RawMessage  `json:"extra"`
	LogPB              json.RawMessage  `json:"log_pb"`
	GlobalDoodleConfig json.RawMessage  `json:"global_doodle_config"`
	Path               string           `json:"path"`
	MockRecallPath     string           `json:"mock_recall_path"`
	StatusCode         FlexInt64        `json:"status_code"`
	StatusMsg          string           `json:"status_msg"`
}

// SearchLiveItem is one entry of the live search data array.  Lives looks like
// an aweme object; the full room payload is in Lives.RawData.
type SearchLiveItem struct {
	Type          FlexInt64       `json:"type"`
	Lives         *Aweme          `json:"lives"`
	RelatedConfig json.RawMessage `json:"related_config"`
}

// LiveRoom is the decoded form of Aweme.RawData for live search results.
type LiveRoom struct {
	ID              FlexString      `json:"id"`
	IDStr           string          `json:"id_str"`
	Status          FlexInt64       `json:"status"`
	OwnerUserID     FlexString      `json:"owner_user_id"`
	Title           string          `json:"title"`
	UserCount       FlexInt64       `json:"user_count"`
	CreateTime      FlexInt64       `json:"create_time"`
	LikeCount       FlexInt64       `json:"like_count"`
	SearchID        FlexString      `json:"search_id"`
	LiveRoomMode    FlexInt64       `json:"live_room_mode"`
	Cover           *Image          `json:"cover"`
	Owner           *LiveOwner      `json:"owner"`
	StreamURL       json.RawMessage `json:"stream_url"`
	Stats           json.RawMessage `json:"stats"`
	RoomViewStats   json.RawMessage `json:"room_view_stats"`
	LinkerMap       json.RawMessage `json:"linker_map"`
	LinkerDetail    json.RawMessage `json:"linker_detail"`
	PackMeta        json.RawMessage `json:"pack_meta"`
	RoomAuth        json.RawMessage `json:"room_auth"`
	RoomCart        json.RawMessage `json:"room_cart"`
	LivingRoomAttrs json.RawMessage `json:"living_room_attrs"`
	Extra           json.RawMessage `json:"extra"`
}

// LiveOwner is the room owner block inside LiveRoom.
type LiveOwner struct {
	ID           FlexString      `json:"id"`
	IDStr        string          `json:"id_str"`
	ShortID      FlexString      `json:"short_id"`
	Nickname     string          `json:"nickname"`
	Signature    string          `json:"signature"`
	DisplayID    string          `json:"display_id"`
	SecUID       string          `json:"sec_uid"`
	WebRID       string          `json:"web_rid"`
	WebcastUID   string          `json:"webcast_uid"`
	Verified     FlexBool        `json:"verified"`
	Status       FlexInt64       `json:"status"`
	AvatarThumb  *Image          `json:"avatar_thumb"`
	AvatarMedium *Image          `json:"avatar_medium"`
	AvatarLarge  *Image          `json:"avatar_large"`
	FollowInfo   json.RawMessage `json:"follow_info"`
	PayGrade     json.RawMessage `json:"pay_grade"`
	FansClub     json.RawMessage `json:"fans_club"`
	UserAttr     json.RawMessage `json:"user_attr"`
	OwnRoom      json.RawMessage `json:"own_room"`
}

// ParseLiveRoom decodes the rawdata string embedded in a live-search aweme.
func (a *Aweme) ParseLiveRoom() (*LiveRoom, error) {
	if a == nil || a.RawData == "" {
		return nil, fmt.Errorf("douyin: aweme has no live rawdata")
	}
	var room LiveRoom
	if err := json.Unmarshal([]byte(a.RawData), &room); err != nil {
		return nil, err
	}
	return &room, nil
}

func missingField(name string) error {
	return fmt.Errorf("douyin: response has no %s", name)
}

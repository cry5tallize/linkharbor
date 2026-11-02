package kuaishou

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"sort"
	"strings"

	"github.com/cry5tallize/xhs_spider_desktop/internal/ks/sign"
)

// maxPages bounds a paginated call so a server that keeps returning the same
// cursor cannot spin forever.
const maxPages = 200

// Author identifies a creator.
type Author struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Avatar string `json:"avatar,omitempty"`
	// Following and Living come straight from the payload; false means the
	// source reported false, not that the field was absent everywhere.
	Following bool `json:"following"`
	Living    bool `json:"living"`
}

// Image is one picture of an image set.
type Image struct {
	URL    string `json:"url"`
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
}

// Tag is one hashtag attached to a work. Type mirrors the payload's own
// discriminator, which is a string even though it looks numeric.
type Tag struct {
	Type string `json:"type,omitempty"`
	Name string `json:"name"`
}

// StreamVariant is one playable rendition of a work.
type StreamVariant struct {
	URL          string `json:"url"`
	BackupURL    string `json:"backup_url,omitempty"`
	Codec        string `json:"codec,omitempty"`
	QualityType  string `json:"quality_type,omitempty"`
	QualityLabel string `json:"quality_label,omitempty"`
	Width        int    `json:"width,omitempty"`
	Height       int    `json:"height,omitempty"`
	AvgBitrate   int64  `json:"avg_bitrate,omitempty"`
}

// Work is one short video or image set.
type Work struct {
	ID      string `json:"id"`
	URL     string `json:"url"`
	Caption string `json:"caption"`
	// Kind is "video" or "images", derived from what the payload carries.
	Kind         string          `json:"kind"`
	Author       Author          `json:"author"`
	CoverURL     string          `json:"cover_url"`
	VideoURL     string          `json:"video_url,omitempty"`
	Images       []Image         `json:"images,omitempty"`
	Streams      []StreamVariant `json:"streams,omitempty"`
	Tags         []Tag           `json:"tags,omitempty"`
	MusicName    string          `json:"music_name,omitempty"`
	Width        int             `json:"width,omitempty"`
	Height       int             `json:"height,omitempty"`
	DurationMS   int64           `json:"duration_ms"`
	ViewCount    Count           `json:"view_count"`
	LikeCount    Count           `json:"like_count"`
	CommentCount Count           `json:"comment_count"`
	CreatedAtMS  int64           `json:"created_at_ms"`
	Liked        bool            `json:"liked"`
	AspectRatio  float64         `json:"aspect_ratio,omitempty"`
	// RiskTag marks content the platform flags; empty means none was reported.
	RiskTag string `json:"risk_tag,omitempty"`
	// CanComment and Danmaku stay nil when the source does not say, which is
	// not the same as a confident false.
	CanComment *bool `json:"can_comment,omitempty"`
	Danmaku    *bool `json:"danmaku,omitempty"`
}

// Comment is one root comment or reply.
type Comment struct {
	ID          string    `json:"id"`
	AuthorID    string    `json:"author_id"`
	AuthorName  string    `json:"author_name"`
	Avatar      string    `json:"avatar,omitempty"`
	Content     string    `json:"content"`
	CreatedAtMS int64     `json:"created_at_ms"`
	LikeCount   Count     `json:"like_count"`
	Liked       bool      `json:"liked"`
	ReplyCount  int       `json:"reply_count,omitempty"`
	Replies     []Comment `json:"replies,omitempty"`
}

// WorkPage is one page of works.
type WorkPage struct {
	Works     []Work `json:"works"`
	Cursor    string `json:"cursor"`
	HasMore   bool   `json:"has_more"`
	SessionID string `json:"session_id,omitempty"`
}

// CommentPage is one page of root comments.
type CommentPage struct {
	Total    Count     `json:"total"`
	Comments []Comment `json:"comments"`
	Cursor   string    `json:"cursor"`
	HasMore  bool      `json:"has_more"`
}

// GraphQLError reports an operation the server rejected. It is not retryable:
// a rejected query stays rejected, and retrying only adds requests.
type GraphQLError struct {
	Operation string
	Messages  []string
}

// ErrWorkUnavailable reports a work the detail endpoint will not serve.
//
// Image sets land here: visionVideoDetail answers status 1040 with every field
// null rather than returning the photos.
var ErrWorkUnavailable = errors.New("kuaishou: work unavailable from the detail endpoint")

// ErrLoginRequired reports a business code meaning the request needs a valid
// www session. The platform answers 109 for endpoints that are not public;
// /rest/v/profile/feed and /rest/v/feed/liked both behave this way.
var ErrLoginRequired = errors.New("kuaishou: login required")

// ErrWorkAuthorRequired reports that the live single-work endpoint refused
// because the author eid was missing or did not match the work. It is the only
// way an image set fails: that endpoint matches principalId against the author,
// and only a /u/<eid>/<photoId> link carries it.
var ErrWorkAuthorRequired = errors.New("kuaishou: the live endpoint needs the work author's eid")

// liveResultNeedsAuthor is the data.result the live endpoint returns when
// principalId is absent or belongs to someone else.
const liveResultNeedsAuthor = 21

// detailStatusNotServed is the status visionVideoDetail returns for an id it has
// no content for.
const detailStatusNotServed = 1040

// resultLoginRequired is the business code for "this path needs a session".
const resultLoginRequired = 109

// snippet renders a short, single-line excerpt for error messages.
func snippet(data []byte) string {
	text := strings.Join(strings.Fields(string(data)), " ")
	const limit = 160
	if runes := []rune(text); len(runes) > limit {
		return string(runes[:limit]) + "…"
	}
	return text
}

func (e *GraphQLError) Error() string {
	return fmt.Sprintf("kuaishou graphql %s rejected: %s", e.Operation, strings.Join(e.Messages, "; "))
}

// WorkDetail returns one work by photo ID.
//
// The response is validated against the requested ID: the detail page also
// loads a recommendation feed, and mistaking its first item for the target work
// silently returns the wrong video.
func (c *Client) WorkDetail(ctx context.Context, photoID string) (*Work, error) {
	data, err := c.WorkDetailRaw(ctx, photoID)
	if err != nil {
		return nil, err
	}
	return ParseWorkDetail(data, photoID)
}

// WorkDetailRaw fetches the raw GraphQL data object for one work.
//
// It exists so a caller can inspect what the platform actually sent when a
// field changes shape; WorkDetail is the parsed convenience wrapper.
func (c *Client) WorkDetailRaw(ctx context.Context, photoID string) (json.RawMessage, error) {
	return c.WorkDetailRawTyped(ctx, photoID, "")
}

// WorkDetailRawTyped additionally sets the query's type variable.
//
// The query declares $type but the captured video request left it unset, so the
// default is empty. It is exposed because the detail endpoint answers an image
// set with status 1040 and an otherwise empty node, and $type is the only
// documented discriminator in the query text.
func (c *Client) WorkDetailRawTyped(ctx context.Context, photoID, workType string) (json.RawMessage, error) {
	photoID = strings.TrimSpace(photoID)
	if photoID == "" {
		return nil, fmt.Errorf("kuaishou: photo ID is required")
	}
	variables := sign.NewObject("photoId", photoID, "page", "detail")
	if workType = strings.TrimSpace(workType); workType != "" {
		variables = sign.NewObject("photoId", photoID, "type", workType, "page", "detail")
	}
	return c.graphql(ctx, "visionVideoDetail", variables,
		wwwOrigin+"/short-video/"+photoID)
}

// ParseWorkDetail parses the GraphQL data object of one work. It performs no
// network access, mirroring ParseLive for the room page.
func ParseWorkDetail(data json.RawMessage, photoID string) (*Work, error) {
	photoID = strings.TrimSpace(photoID)
	if photoID == "" {
		return nil, fmt.Errorf("kuaishou: photo ID is required")
	}

	var payload struct {
		VisionVideoDetail *struct {
			Status       int        `json:"status"`
			Type         int        `json:"type"`
			Author       authorNode `json:"author"`
			Photo        photoNode  `json:"photo"`
			Tags         []Tag      `json:"tags"`
			Danmaku      *bool      `json:"danmakuSwitch"`
			CommentLimit *struct {
				CanAddComment int `json:"canAddComment"`
			} `json:"commentLimit"`
		} `json:"visionVideoDetail"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("kuaishou: decode work detail: %w", err)
	}
	node := payload.VisionVideoDetail
	if node == nil {
		return nil, fmt.Errorf("kuaishou: work %s has no detail node", photoID)
	}
	if node.Status != 1 {
		if node.Status == detailStatusNotServed {
			return nil, fmt.Errorf("%w: work %s answered status %d with an empty node; "+
				"the work is not a video, has been removed, or is not visible to this session",
				ErrWorkUnavailable, photoID, node.Status)
		}
		return nil, fmt.Errorf("kuaishou: work %s returned status %d", photoID, node.Status)
	}
	if node.Photo.ID != photoID {
		return nil, fmt.Errorf("kuaishou: work %s answered with id %q", photoID, node.Photo.ID)
	}
	// Tags, comment and danmaku switches live on the detail node, not on the
	// photo node, so they travel separately.
	extras := detailExtras{Tags: node.Tags, Danmaku: node.Danmaku}
	if node.CommentLimit != nil {
		canComment := node.CommentLimit.CanAddComment == 1
		extras.CanComment = &canComment
	}
	work := node.Photo.toWork(node.Author, extras)
	return &work, nil
}

// WorkComments returns one page of a work's root comments.
//
// Replies are embedded in the root comment when the page chose to include them;
// use SubComments to page through replies explicitly.
func (c *Client) WorkComments(ctx context.Context, photoID, cursor string) (*CommentPage, error) {
	photoID = strings.TrimSpace(photoID)
	if photoID == "" {
		return nil, fmt.Errorf("kuaishou: photo ID is required")
	}
	data, err := c.graphql(ctx, "commentListQuery",
		sign.NewObject("photoId", photoID, "pcursor", cursor),
		wwwOrigin+"/short-video/"+photoID)
	if err != nil {
		return nil, err
	}

	var payload struct {
		VisionCommentList *struct {
			CommentCountV2 Count         `json:"commentCountV2"`
			CommentCount   Count         `json:"commentCount"`
			PcursorV2      string        `json:"pcursorV2"`
			Pcursor        string        `json:"pcursor"`
			RootCommentsV2 []commentNode `json:"rootCommentsV2"`
			RootComments   []commentNode `json:"rootComments"`
		} `json:"visionCommentList"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return nil, fmt.Errorf("kuaishou: decode comments: %w", err)
	}
	node := payload.VisionCommentList
	if node == nil {
		return nil, fmt.Errorf("kuaishou: work %s has no comment node", photoID)
	}

	// The legacy fields are null and the server has moved to the V2 ones, so V2
	// is preferred when it carries anything at all.
	page := &CommentPage{Total: node.CommentCountV2, Cursor: node.PcursorV2}
	if page.Total == 0 {
		page.Total = node.CommentCount
	}
	if page.Cursor == "" {
		page.Cursor = node.Pcursor
	}
	for _, item := range node.RootCommentsV2 {
		page.Comments = append(page.Comments, item.toComment())
	}
	if len(page.Comments) == 0 {
		for _, item := range node.RootComments {
			page.Comments = append(page.Comments, item.toComment())
		}
	}
	page.HasMore = hasMoreCursor(page.Cursor, len(page.Comments))
	return page, nil
}

// UserWorks returns one page of a creator's works.
func (c *Client) UserWorks(ctx context.Context, eid, cursor string) (*WorkPage, error) {
	eid = strings.TrimSpace(eid)
	if eid == "" {
		return nil, fmt.Errorf("kuaishou: eid is required")
	}
	body := sign.NewObject("user_id", eid, "pcursor", cursor, "page", "profile")
	response, err := c.do(ctx, requestSpec{
		method:   http.MethodPost,
		base:     wwwOrigin,
		path:     "/rest/v/profile/feed",
		body:     body,
		sendBody: true,
		kind:     kindXHR,
		referer:  wwwOrigin + "/profile/" + url.PathEscape(eid),
	})
	if err != nil {
		return nil, err
	}
	return decodeWorkFeed("/rest/v/profile/feed", response.Body)
}

// SearchWorks returns one page of works matching a keyword.
//
// The first page and the continuations send different bodies: continuations
// replace page/webPageArea with the searchSessionId the server returned, and
// mixing the two shapes changes the request profile.
func (c *Client) SearchWorks(ctx context.Context, keyword, cursor, sessionID string) (*WorkPage, error) {
	keyword = strings.TrimSpace(keyword)
	if keyword == "" {
		return nil, fmt.Errorf("kuaishou: keyword is required")
	}
	var body sign.Object
	if cursor == "" {
		body = sign.NewObject("keyword", keyword, "page", "search", "webPageArea", "", "pcursor", "")
	} else {
		body = sign.NewObject("keyword", keyword, "pcursor", cursor, "searchSessionId", sessionID)
	}
	response, err := c.do(ctx, requestSpec{
		method:   http.MethodPost,
		base:     wwwOrigin,
		path:     "/rest/v/search/feed",
		body:     body,
		sendBody: true,
		kind:     kindXHR,
		referer:  wwwOrigin + "/search/video?searchKey=" + url.QueryEscape(keyword),
	})
	if err != nil {
		return nil, err
	}
	return decodeWorkFeed("/rest/v/search/feed", response.Body)
}

// HotFeed returns one page of the recommendation feed.
//
// The first page is a zero-length POST; continuations send the literal "{}".
// The body never carries a cursor, so pagination is driven by the cursor the
// server hands back.
func (c *Client) HotFeed(ctx context.Context, cursor string) (*WorkPage, error) {
	var body sign.Object
	if cursor != "" {
		body = sign.Object{}
	}
	response, err := c.do(ctx, requestSpec{
		method:   http.MethodPost,
		base:     wwwOrigin,
		path:     "/rest/v/feed/hot",
		body:     body,
		sendBody: body != nil,
		kind:     kindXHR,
		referer:  wwwOrigin + "/new-reco",
	})
	if err != nil {
		return nil, err
	}
	return decodeWorkFeed("/rest/v/feed/hot", response.Body)
}

// AllComments pages through a work's root comments.
func (c *Client) AllComments(ctx context.Context, photoID string, limit int) ([]Comment, error) {
	var (
		all    []Comment
		cursor string
	)
	for page := 0; page < maxPages; page++ {
		if err := ctx.Err(); err != nil {
			return all, err
		}
		result, err := c.WorkComments(ctx, photoID, cursor)
		if err != nil {
			return all, err
		}
		all = append(all, result.Comments...)
		if limit > 0 && len(all) >= limit {
			return all[:limit], nil
		}
		if !result.HasMore || result.Cursor == cursor {
			break
		}
		cursor = result.Cursor
	}
	return all, nil
}

// AllUserWorks pages through a creator's works.
func (c *Client) AllUserWorks(ctx context.Context, eid string, limit int) ([]Work, error) {
	var (
		all    []Work
		cursor string
	)
	for page := 0; page < maxPages; page++ {
		if err := ctx.Err(); err != nil {
			return all, err
		}
		result, err := c.UserWorks(ctx, eid, cursor)
		if err != nil {
			return all, err
		}
		all = append(all, result.Works...)
		if limit > 0 && len(all) >= limit {
			return all[:limit], nil
		}
		if !result.HasMore || result.Cursor == cursor {
			break
		}
		cursor = result.Cursor
	}
	return all, nil
}

// FetchWork returns one work, using the richest source that has it.
//
// The www detail endpoint carries manifests and bitrate metadata but answers an
// image set with an empty node, so a work it refuses falls back to the live
// site's single-photo endpoint.
//
// The live endpoint requires the author's eid as principalId and only works when
// it matches the work's author, so an image set can only be resolved from a
// reference that carries it — a /u/<eid>/<photoId> link. A bare photo id or a
// share link cannot resolve an image set.
func (c *Client) FetchWork(ctx context.Context, ref WorkRef) (*Work, error) {
	result, err := c.FetchWorkWithRaw(ctx, ref)
	if err != nil && result.FallbackCause != nil {
		return nil, errors.Join(result.FallbackCause, err)
	}
	return result.Work, err
}

// WorkResult keeps a decoded work together with the response it came from.
type WorkResult struct {
	Work *Work
	// Raw is the GraphQL data object for www, or the full live response body,
	// exactly as received. It is only populated when decoding succeeds.
	Raw json.RawMessage
	// FallbackCause is the www failure that led to a live request. It remains
	// available if that request fails; err then reports the final failure.
	FallbackCause error
}

// FetchWorkWithRaw uses the same source selection as FetchWork and preserves
// the selected response for snapshots. On failure it returns the last error,
// separately from FallbackCause, so callers can classify the final outcome
// without mistaking an earlier endpoint refusal for the cause of failure.
func (c *Client) FetchWorkWithRaw(ctx context.Context, ref WorkRef) (WorkResult, error) {
	body, err := c.WorkDetailRaw(ctx, ref.ID)
	var work *Work
	if err == nil {
		work, err = ParseWorkDetail(body, ref.ID)
	}
	if err == nil {
		return WorkResult{Work: work, Raw: body}, nil
	}
	// Risk control and cancellation are not "this endpoint has nothing to say";
	// trying a second endpoint would spend another request for nothing.
	if !worthTryingLive(err) {
		return WorkResult{}, err
	}
	result := WorkResult{FallbackCause: err}
	body, liveErr := c.LiveWorkRaw(ctx, ref.ID, ref.EID)
	if liveErr != nil {
		return result, liveErr
	}
	work, liveErr = ParseLiveWork(body, ref.ID)
	if liveErr != nil {
		return result, liveErr
	}
	result.Work, result.Raw = work, body
	return result, nil
}

// worthTryingLive reports whether a www failure justifies asking the live site.
//
// Any "this endpoint has no content" answer qualifies, including login-required:
// the live endpoint authenticates with a different session, so a www cookie
// problem says nothing about whether it will work.
func worthTryingLive(err error) bool {
	switch {
	case err == nil:
		return false
	case errors.Is(err, ErrRiskControl):
		return false
	case errors.Is(err, context.Canceled), errors.Is(err, context.DeadlineExceeded):
		return false
	}
	return true
}

// LiveWorkRaw fetches one work through the live site.
//
// The live site serves a single photo by id at /live_api/profile/feedbyid, which
// is signed and authenticates with the live session rather than the www one.
//
// eid is not optional in practice: the endpoint echoes it back as principalId
// and the server matches it against the work's author. A wrong or missing value
// answers {"data":{"result":21}} with no work. Only a /u/<eid>/<photoId> link
// carries the eid, so that is the only input that can resolve an image set.
func (c *Client) LiveWorkRaw(ctx context.Context, photoID, eid string) ([]byte, error) {
	photoID = strings.TrimSpace(photoID)
	if photoID == "" {
		return nil, fmt.Errorf("kuaishou: photo ID is required")
	}
	query := sign.NewObject("photoId", photoID)
	referer := origin + "/"
	if eid = strings.TrimSpace(eid); eid != "" {
		query = query.Set("principalId", eid)
		referer = origin + "/u/" + url.PathEscape(eid)
	}
	response, err := c.do(ctx, requestSpec{
		method:  http.MethodGet,
		path:    "/live_api/profile/feedbyid",
		query:   query,
		kind:    kindXHR,
		referer: referer,
	})
	if err != nil {
		return nil, err
	}
	return response.Body, nil
}

// ParseLiveWork parses the live site's single-work payload.
//
// This shape is poorer than the www detail one: there is no caption and no
// manifest, only a cover, the image list, a play URL and display counters. It
// exists because it is the only source that serves image sets.
func ParseLiveWork(body []byte, photoID string) (*Work, error) {
	photoID = strings.TrimSpace(photoID)
	if photoID == "" {
		return nil, fmt.Errorf("kuaishou: photo ID is required")
	}

	var envelope struct {
		Result int `json:"result"`
		Data   struct {
			// The refusal code sits inside data, next to currentWork.
			Result      int           `json:"result"`
			CurrentWork *liveWorkNode `json:"currentWork"`
		} `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, fmt.Errorf("kuaishou: decode live work: %w", err)
	}
	switch {
	case envelope.Result == resultLoginRequired:
		return nil, fmt.Errorf("%w: /live_api/profile/feedbyid answered 109", ErrLoginRequired)
	case envelope.Result != 0 && envelope.Result != 1:
		return nil, fmt.Errorf("kuaishou: /live_api/profile/feedbyid returned result=%d: %s",
			envelope.Result, snippet(body))
	case envelope.Data.Result == liveResultNeedsAuthor:
		return nil, fmt.Errorf("%w: work %s answered 21; pass a /u/<eid>/<photoId> link "+
			"or set WorkRef.EID to the author's eid", ErrWorkAuthorRequired, photoID)
	case envelope.Data.Result != 0 && envelope.Data.Result != 1:
		return nil, fmt.Errorf("kuaishou: /live_api/profile/feedbyid returned result=%d: %s",
			envelope.Data.Result, snippet(body))
	}
	node := envelope.Data.CurrentWork
	if node == nil || node.ID == "" {
		return nil, fmt.Errorf("%w: work %s is absent from the live payload", ErrWorkUnavailable, photoID)
	}
	if node.ID != photoID {
		return nil, fmt.Errorf("kuaishou: work %s answered with id %q", photoID, node.ID)
	}

	images := make([]Image, 0, len(node.ImgURLs))
	for index, raw := range node.ImgURLs {
		image := Image{URL: raw}
		if index < len(node.ImgSizes) {
			image.Width, image.Height = node.ImgSizes[index].W, node.ImgSizes[index].H
		}
		images = append(images, image)
	}

	work := &Work{
		ID:  node.ID,
		URL: wwwOrigin + "/short-video/" + node.ID,
		Author: Author{
			ID: node.Author.ID, Name: node.Author.Name,
			Avatar: node.Author.Avatar, Living: node.Author.Living,
		},
		CoverURL:  node.Poster,
		VideoURL:  node.PlayURL,
		Images:    images,
		MusicName: node.MusicName,
		Width:     node.Width,
		Height:    node.Height,
		// LikeCount falls back to the display string when the numeric field is
		// missing; ViewCount and CommentCount only exist as display strings.
		LikeCount:    node.Counts.Like,
		ViewCount:    node.Counts.DisplayView,
		CommentCount: node.Counts.DisplayComment,
		Liked:        node.Liked,
		// The live payload nests the publish time under author; the CDN date
		// path in poster agrees with it, so it is the work's time, not the
		// author's signup time.
		CreatedAtMS: node.Author.Timestamp,
	}
	if work.LikeCount == 0 {
		work.LikeCount = node.Counts.DisplayLike
	}
	if node.Width > 0 && node.Height > 0 {
		work.AspectRatio = float64(node.Width) / float64(node.Height)
	}
	work.Kind = workKind(work)
	return work, nil
}

// liveWorkNode is the live site's single-work shape.
type liveWorkNode struct {
	ID        string   `json:"id"`
	Poster    string   `json:"poster"`
	Width     int      `json:"width"`
	Height    int      `json:"height"`
	WorkType  string   `json:"workType"`
	Type      string   `json:"type"`
	Liked     bool     `json:"liked"`
	PlayURL   string   `json:"playUrl"`
	MusicName string   `json:"musicName"`
	ImgURLs   []string `json:"imgUrls"`
	ImgSizes  []struct {
		W int `json:"w"`
		H int `json:"h"`
	} `json:"imgSizes"`
	Counts struct {
		Like           Count `json:"like"`
		DisplayView    Count `json:"displayView"`
		DisplayLike    Count `json:"displayLike"`
		DisplayComment Count `json:"displayComment"`
	} `json:"counts"`
	Author struct {
		ID        string `json:"id"`
		Name      string `json:"name"`
		Avatar    string `json:"avatar"`
		Living    bool   `json:"living"`
		Timestamp int64  `json:"timestamp"`
	} `json:"author"`
}

// MediaURLs lists the addresses a downloader would fetch.
//
// An image set returns every picture in payload order. A video returns its
// playable rendition first, then the remaining renditions ordered by bitrate
// descending, with duplicates dropped. This package never fetches media; the
// result is what a caller hands to its own download layer.
func (w Work) MediaURLs() []string {
	if len(w.Images) > 0 {
		urls := make([]string, 0, len(w.Images))
		for _, image := range w.Images {
			if image.URL != "" {
				urls = append(urls, image.URL)
			}
		}
		return urls
	}

	streams := make([]StreamVariant, 0, len(w.Streams))
	for _, stream := range w.Streams {
		if stream.URL != "" {
			streams = append(streams, stream)
		}
	}
	sort.SliceStable(streams, func(i, j int) bool {
		return streams[i].AvgBitrate > streams[j].AvgBitrate
	})

	urls := make([]string, 0, len(streams)+1)
	add := func(url string) {
		if url == "" {
			return
		}
		for _, existing := range urls {
			if existing == url {
				return
			}
		}
		urls = append(urls, url)
	}
	add(w.VideoURL)
	for _, stream := range streams {
		add(stream.URL)
	}
	return urls
}

// AllSearchWorks pages through search results up to limit.
//
// The first page carries the searchSessionId that every continuation must echo,
// so the loop keeps it from the previous response.
func (c *Client) AllSearchWorks(ctx context.Context, keyword string, limit int) ([]Work, error) {
	var (
		all       []Work
		cursor    string
		sessionID string
	)
	for page := 0; page < maxPages; page++ {
		if err := ctx.Err(); err != nil {
			return all, err
		}
		result, err := c.SearchWorks(ctx, keyword, cursor, sessionID)
		if err != nil {
			return all, err
		}
		all = append(all, result.Works...)
		if limit > 0 && len(all) >= limit {
			return all[:limit], nil
		}
		if !result.HasMore || result.Cursor == cursor {
			break
		}
		cursor = result.Cursor
		if result.SessionID != "" {
			sessionID = result.SessionID
		}
	}
	return all, nil
}

// graphql posts one operation and returns its data object.
func (c *Client) graphql(ctx context.Context, operation string, variables sign.Object, referer string) (json.RawMessage, error) {
	query, ok := gqlQueries[operation]
	if !ok {
		return nil, fmt.Errorf("kuaishou: no query text for graphql operation %q", operation)
	}
	body := sign.NewObject(
		"operationName", operation,
		"variables", variables,
		"query", query,
	)
	response, err := c.do(ctx, requestSpec{
		method:   http.MethodPost,
		base:     wwwOrigin,
		path:     "/graphql",
		body:     body,
		sendBody: true,
		kind:     kindXHR,
		referer:  referer,
	})
	if err != nil {
		return nil, err
	}

	var envelope struct {
		Data   json.RawMessage `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}
	if err := json.Unmarshal(response.Body, &envelope); err != nil {
		return nil, fmt.Errorf("kuaishou: decode graphql envelope: %w", err)
	}
	if len(envelope.Errors) > 0 {
		messages := make([]string, 0, len(envelope.Errors))
		for _, item := range envelope.Errors {
			messages = append(messages, item.Message)
		}
		return nil, &GraphQLError{Operation: operation, Messages: messages}
	}
	return envelope.Data, nil
}

// feedEnvelope is the REST feed shape shared by profile/feed, search/feed and
// feed/hot.
type feedEnvelope struct {
	Result          int    `json:"result"`
	Pcursor         string `json:"pcursor"`
	SearchSessionID string `json:"searchSessionId"`
	Feeds           []struct {
		Photo  photoNode  `json:"photo"`
		Author authorNode `json:"author"`
	} `json:"feeds"`
}

func decodeWorkFeed(endpoint string, body []byte) (*WorkPage, error) {
	var envelope feedEnvelope
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, fmt.Errorf("kuaishou: decode feed: %w", err)
	}
	switch envelope.Result {
	case 0, 1:
	case resultLoginRequired:
		return nil, fmt.Errorf("%w: %s answered 109; the cookie carries no www session "+
			"(kuaishou.server.webday7_st and _ph) — copy it from www.kuaishou.com while logged in",
			ErrLoginRequired, endpoint)
	default:
		return nil, fmt.Errorf("kuaishou: %s returned result=%d: %s",
			endpoint, envelope.Result, snippet(body))
	}
	page := &WorkPage{Cursor: envelope.Pcursor, SessionID: envelope.SearchSessionID}
	for _, feed := range envelope.Feeds {
		page.Works = append(page.Works, feed.Photo.toWork(feed.Author, detailExtras{}))
	}
	page.HasMore = hasMoreCursor(page.Cursor, len(page.Works))
	return page, nil
}

// hasMoreCursor treats the platform's end-of-list markers as "no more".
func hasMoreCursor(cursor string, got int) bool {
	if got == 0 {
		return false
	}
	switch cursor {
	case "", "no_more", "-1", "0":
		return false
	}
	return true
}

// --- wire models -----------------------------------------------------------

type authorNode struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	HeaderURL string `json:"headerUrl"`
	Following bool   `json:"following"`
	Living    struct {
		Living bool `json:"living"`
	} `json:"livingInfo"`
}

type commentNode struct {
	CommentID       string        `json:"commentId"`
	AuthorID        string        `json:"authorId"`
	AuthorName      string        `json:"authorName"`
	Content         string        `json:"content"`
	HeadURL         string        `json:"headurl"`
	Timestamp       int64         `json:"timestamp"`
	LikedCount      Count         `json:"likedCount"`
	Liked           bool          `json:"liked"`
	SubCommentCount int           `json:"subCommentCount"`
	SubComments     []commentNode `json:"subComments"`
}

func (n commentNode) toComment() Comment {
	comment := Comment{
		ID:          n.CommentID,
		AuthorID:    n.AuthorID,
		AuthorName:  n.AuthorName,
		Avatar:      n.HeadURL,
		Content:     n.Content,
		CreatedAtMS: n.Timestamp,
		LikeCount:   n.LikedCount,
		Liked:       n.Liked,
		ReplyCount:  n.SubCommentCount,
	}
	if len(n.SubComments) > 0 {
		comment.Replies = make([]Comment, 0, len(n.SubComments))
		for _, reply := range n.SubComments {
			comment.Replies = append(comment.Replies, reply.toComment())
		}
	}
	return comment
}

// stringList accepts either a single string or an array of strings. The
// platform returns backupUrl in both shapes, and a mismatch used to abort the
// whole detail parse.
type stringList []string

func (l *stringList) UnmarshalJSON(data []byte) error {
	if len(data) == 0 || string(data) == "null" {
		*l = nil
		return nil
	}
	if data[0] == '[' {
		var values []string
		if err := json.Unmarshal(data, &values); err != nil {
			*l = nil
			return nil
		}
		*l = values
		return nil
	}
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		*l = nil
		return nil
	}
	if value == "" {
		*l = nil
		return nil
	}
	*l = stringList{value}
	return nil
}

// first returns the primary entry, or an empty string.
func (l stringList) first() string {
	if len(l) == 0 {
		return ""
	}
	return l[0]
}

type representationNode struct {
	URL          string     `json:"url"`
	BackupURL    stringList `json:"backupUrl"`
	QualityType  string     `json:"qualityType"`
	QualityLabel string     `json:"qualityLabel"`
	Width        int        `json:"width"`
	Height       int        `json:"height"`
	AvgBitrate   int64      `json:"avgBitrate"`
}

type manifestNode struct {
	AdaptationSet []struct {
		Representation []representationNode `json:"representation"`
	} `json:"adaptationSet"`
}

// UnmarshalJSON tolerates the shapes seen in the wild: an object, null, or a
// plain string on older responses. Manifest type drift must not abort the whole
// detail parse, because the cover, caption and counters are still usable.
func (m *manifestNode) UnmarshalJSON(data []byte) error {
	if len(data) == 0 || data[0] != '{' {
		*m = manifestNode{}
		return nil
	}
	type plain manifestNode
	var decoded plain
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*m = manifestNode(decoded)
	return nil
}

func (m manifestNode) variants(codec string) []StreamVariant {
	var out []StreamVariant
	for _, set := range m.AdaptationSet {
		for _, item := range set.Representation {
			if item.URL == "" {
				continue
			}
			out = append(out, StreamVariant{
				URL:          item.URL,
				BackupURL:    item.BackupURL.first(),
				Codec:        codec,
				QualityType:  item.QualityType,
				QualityLabel: item.QualityLabel,
				Width:        item.Width,
				Height:       item.Height,
				AvgBitrate:   item.AvgBitrate,
			})
		}
	}
	return out
}

// flexString accepts either a string or an array of strings and keeps the first
// entry. The atlas CDN field appears in both shapes.
type flexString string

func (f *flexString) UnmarshalJSON(data []byte) error {
	if len(data) == 0 || string(data) == "null" {
		*f = ""
		return nil
	}
	if data[0] == '[' {
		var values []string
		if err := json.Unmarshal(data, &values); err != nil {
			*f = ""
			return nil
		}
		if len(values) > 0 {
			*f = flexString(values[0])
		}
		return nil
	}
	var value string
	if err := json.Unmarshal(data, &value); err != nil {
		*f = ""
		return nil
	}
	*f = flexString(value)
	return nil
}

type atlasNode struct {
	CDN  flexString `json:"cdn"`
	List []string   `json:"list"`
}

// UnmarshalJSON tolerates a missing, null or non-object atlas, for the same
// reason as manifestNode.
func (a *atlasNode) UnmarshalJSON(data []byte) error {
	if len(data) == 0 || data[0] != '{' {
		*a = atlasNode{}
		return nil
	}
	type plain atlasNode
	var decoded plain
	if err := json.Unmarshal(data, &decoded); err != nil {
		return err
	}
	*a = atlasNode(decoded)
	return nil
}

type photoNode struct {
	ID             string         `json:"id"`
	Caption        string         `json:"caption"`
	CoverURL       string         `json:"coverUrl"`
	PhotoURL       string         `json:"photoUrl"`
	PhotoH265URL   string         `json:"photoH265Url"`
	Duration       int64          `json:"duration"`
	ViewCount      Count          `json:"viewCount"`
	LikeCount      Count          `json:"likeCount"`
	RealLikeCount  Count          `json:"realLikeCount"`
	CommentCount   Count          `json:"commentCount"`
	Timestamp      int64          `json:"timestamp"`
	VideoRatio     float64        `json:"videoRatio"`
	Liked          bool           `json:"liked"`
	RiskTagContent string         `json:"riskTagContent"`
	Manifest       manifestNode   `json:"manifest"`
	ManifestH265   manifestNode   `json:"manifestH265"`
	VideoResource  codecResources `json:"videoResource"`
	Atlas          atlasNode      `json:"atlas"`
}

// codecResources is the labelled per-codec manifest set. When present it is the
// authoritative source; manifest and manifestH265 repeat the same URLs without
// a codec label.
type codecResources struct {
	H264 manifestNode `json:"h264"`
	HEVC manifestNode `json:"hevc"`
}

// detailExtras carries the fields that live on the detail node rather than on
// the photo node.
type detailExtras struct {
	Tags       []Tag
	CanComment *bool
	Danmaku    *bool
}

func (p photoNode) toWork(author authorNode, extras detailExtras) Work {
	work := Work{
		ID:      p.ID,
		URL:     wwwOrigin + "/short-video/" + p.ID,
		Caption: p.Caption,
		Author: Author{
			ID:        author.ID,
			Name:      author.Name,
			Avatar:    author.HeaderURL,
			Following: author.Following,
			Living:    author.Living.Living,
		},
		CoverURL:     p.CoverURL,
		VideoURL:     p.PhotoURL,
		DurationMS:   p.Duration,
		ViewCount:    p.ViewCount,
		LikeCount:    p.LikeCount,
		CommentCount: p.CommentCount,
		CreatedAtMS:  p.Timestamp,
		Liked:        p.Liked,
		AspectRatio:  p.VideoRatio,
		RiskTag:      p.RiskTagContent,
		Tags:         extras.Tags,
		CanComment:   extras.CanComment,
		Danmaku:      extras.Danmaku,
	}
	if work.LikeCount == 0 {
		work.LikeCount = p.RealLikeCount
	}
	if work.VideoURL == "" {
		work.VideoURL = p.PhotoH265URL
	}
	// Image sets list relative paths against a CDN host.
	for _, item := range p.Atlas.List {
		switch {
		case item == "":
		case strings.HasPrefix(item, "http://"), strings.HasPrefix(item, "https://"):
			work.Images = append(work.Images, Image{URL: item})
		case p.Atlas.CDN != "":
			work.Images = append(work.Images, Image{URL: "https://" + string(p.Atlas.CDN) + item})
		default:
			work.Images = append(work.Images, Image{URL: item})
		}
	}
	work.Streams = p.streamVariants()
	work.Kind = workKind(&work)
	return work
}

// streamVariants collects every rendition, preferring the codec-labelled set and
// dropping the unlabelled duplicates that repeat the same URLs.
func (p photoNode) streamVariants() []StreamVariant {
	var out []StreamVariant
	add := func(variants []StreamVariant) {
		for _, candidate := range variants {
			duplicate := false
			for _, existing := range out {
				if existing.URL == candidate.URL {
					duplicate = true
					break
				}
			}
			if duplicate {
				continue
			}
			out = append(out, candidate)
		}
	}
	add(p.VideoResource.H264.variants("h264"))
	add(p.VideoResource.HEVC.variants("hevc"))
	add(p.Manifest.variants(""))
	add(p.ManifestH265.variants("hevc"))
	return out
}

// workKind derives the content kind from what the payload actually carries.
func workKind(work *Work) string {
	switch {
	case len(work.Images) > 0:
		return "images"
	case work.VideoURL != "" || len(work.Streams) > 0:
		return "video"
	}
	return ""
}

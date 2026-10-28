package kuaishou

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
)

func TestQueryTextsAreUnchanged(t *testing.T) {
	for name, text := range gqlQueries {
		sum := sha256.Sum256([]byte(text))
		got := hex.EncodeToString(sum[:])
		if want := gqlQueryDigests[name]; got != want {
			t.Errorf("%s text changed: %s != %s\nregenerate with testdata/genqueries.py instead of editing", name, got, want)
		}
	}
	if !strings.HasPrefix(gqlQueries["visionVideoDetail"], "query visionVideoDetail($photoId: String, $type: String, $page: String, $webPageArea: String) {") {
		t.Fatal("visionVideoDetail lost its operation signature")
	}
	if !strings.HasPrefix(gqlQueries["commentListQuery"], "query commentListQuery($photoId: String, $pcursor: String) {") {
		t.Fatal("commentListQuery lost its operation signature")
	}
}

func TestCountParsing(t *testing.T) {
	cases := []struct {
		name string
		json string
		want Count
	}{
		{"number", `12345`, 12345},
		{"float", `1234.6`, 1235},
		{"numeric string", `"12345"`, 12345},
		{"comma separated", `"1,234"`, 1234},
		{"wan", `"74万"`, 740000},
		{"wan with fraction", `"1.2万"`, 12000},
		{"yi", `"3亿"`, 300000000},
		{"latin k", `"12.3k"`, 12300},
		{"null", `null`, 0},
		{"object", `{"a":1}`, 0},
		{"garbage", `"n/a"`, 0},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			var got Count
			if err := json.Unmarshal([]byte(testCase.json), &got); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			if got != testCase.want {
				t.Fatalf("got %d, want %d", got, testCase.want)
			}
		})
	}
}

const detailResponse = `{"data":{"visionVideoDetail":{"status":1,` +
	`"author":{"id":"3xau","name":"anchor","headerUrl":"https://a/1"},` +
	`"photo":{"id":"3xabc","caption":"hello","coverUrl":"https://c/1",` +
	`"photoUrl":"https://v/1","duration":15000,"likeCount":"1.2万",` +
	`"viewCount":100,"timestamp":1700000000000,"videoRatio":0.56,` +
	`"manifest":{"adaptationSet":[{"representation":[{"url":"https://v/1.flv",` +
	`"qualityType":"HIGH","width":720,"height":1280,"avgBitrate":2000}]}]}}}}}`

func TestWorkDetail(t *testing.T) {
	var seenBody []byte
	c := localClient(t, Config{Cookie: "kwfv1=FP; userId=7"}, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/graphql" {
			t.Errorf("unexpected request %s %s", r.Method, r.URL)
		}
		if r.Header.Get("Origin") != wwwOrigin {
			t.Errorf("Origin = %q, want %q", r.Header.Get("Origin"), wwwOrigin)
		}
		if r.Header.Get("kww") != "FP" {
			t.Errorf("kww = %q, want the page snapshot", r.Header.Get("kww"))
		}
		// /graphql is not on the www signature whitelist.
		if got := r.URL.Query().Get("__NS_hxfalcon"); got != "" {
			t.Errorf("graphql must not be signed, got %q", got)
		}
		seenBody, _ = io.ReadAll(r.Body)
		io.WriteString(w, detailResponse)
	})

	work, err := c.WorkDetail(context.Background(), "3xabc")
	if err != nil {
		t.Fatalf("detail: %v", err)
	}
	if work.ID != "3xabc" || work.Caption != "hello" || work.Author.Name != "anchor" {
		t.Fatalf("unexpected work %+v", work)
	}
	if work.LikeCount != 12000 {
		t.Fatalf("like count = %d, want 12000", work.LikeCount)
	}
	if work.URL != wwwOrigin+"/short-video/3xabc" {
		t.Fatalf("unexpected URL %q", work.URL)
	}
	if len(work.Streams) != 1 || work.Streams[0].URL != "https://v/1.flv" {
		t.Fatalf("unexpected streams %+v", work.Streams)
	}

	var body struct {
		OperationName string         `json:"operationName"`
		Variables     map[string]any `json:"variables"`
		Query         string         `json:"query"`
	}
	if err := json.Unmarshal(seenBody, &body); err != nil {
		t.Fatalf("decode sent body: %v", err)
	}
	if body.OperationName != "visionVideoDetail" {
		t.Errorf("operationName = %q", body.OperationName)
	}
	if body.Variables["photoId"] != "3xabc" || body.Variables["page"] != "detail" {
		t.Errorf("variables = %v", body.Variables)
	}
	// The server matches the query text itself, so the exact stored bytes must
	// go out unchanged.
	if body.Query != gqlQueries["visionVideoDetail"] {
		t.Error("the query text sent differs from the stored literal")
	}
}

// TestWorkDetailToleratesFieldShapeDrift pins the two shapes that used to abort
// the whole parse: backupUrl as an array, and a manifest that is not an object.
func TestWorkDetailToleratesFieldShapeDrift(t *testing.T) {
	const response = `{"data":{"visionVideoDetail":{"status":1,` +
		`"author":{"id":"3xau","name":"n"},"photo":{"id":"3xabc","caption":"c",` +
		`"manifest":{"adaptationSet":[{"representation":[` +
		`{"url":"https://v/1.flv","backupUrl":["https://b/1","https://b/2"]},` +
		`{"url":"https://v/2.flv","backupUrl":"https://b/3"}]}]},` +
		`"manifestH265":"not-an-object"}}}}`

	c := localClient(t, Config{Cookie: "kwfv1=FP"}, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, response)
	})
	work, err := c.WorkDetail(context.Background(), "3xabc")
	if err != nil {
		t.Fatalf("detail: %v", err)
	}
	if len(work.Streams) != 2 {
		t.Fatalf("streams = %+v", work.Streams)
	}
	if work.Streams[0].BackupURL != "https://b/1" {
		t.Fatalf("array backupUrl should keep the first entry, got %q", work.Streams[0].BackupURL)
	}
	if work.Streams[1].BackupURL != "https://b/3" {
		t.Fatalf("string backupUrl should still work, got %q", work.Streams[1].BackupURL)
	}
}

// TestWorkDetailUnavailableIsTyped pins the code an image set gets: status 1040
// with an empty node, which must not look like a transport failure.
func TestWorkDetailUnavailableIsTyped(t *testing.T) {
	c := localClient(t, Config{}, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"data":{"visionVideoDetail":{"status":1040,"type":null,`+
			`"author":null,"photo":null,"__typename":"VisionVideoDetail"}}}`)
	})
	_, err := c.WorkDetail(context.Background(), "3ximage")
	if !errors.Is(err, ErrWorkUnavailable) {
		t.Fatalf("want ErrWorkUnavailable, got %v", err)
	}
}

// TestFeedLoginRequiredIsTyped pins code 109: the feed endpoints are not public,
// so a cookie without a www session must produce an actionable error instead of
// a bare result number.
func TestFeedLoginRequiredIsTyped(t *testing.T) {
	c := localClient(t, Config{Cookie: "did=web_1"}, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"result":109,"error_msg":"need login"}`)
	})
	_, err := c.UserWorks(context.Background(), "3xau", "")
	if !errors.Is(err, ErrLoginRequired) {
		t.Fatalf("want ErrLoginRequired, got %v", err)
	}
	if !strings.Contains(err.Error(), "kuaishou.server.webday7_st") {
		t.Fatalf("the error should say which cookie is missing: %v", err)
	}
}

func TestFeedUnknownResultCarriesBody(t *testing.T) {
	c := localClient(t, Config{Cookie: "did=web_1"}, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"result":42,"error_msg":"something else"}`)
	})
	_, err := c.UserWorks(context.Background(), "3xau", "")
	if err == nil || !strings.Contains(err.Error(), "result=42") || !strings.Contains(err.Error(), "something else") {
		t.Fatalf("unexpected error %v", err)
	}
}

// liveWorkPayload is the shape the live single-work endpoint returns for an
// image set, captured from a real session.
const liveWorkPayload = `{"data":{"currentWork":{"id":"3x5sis96ki85stk",` +
	`"poster":"https://p23.a.yximgs.com/cover.jpg","width":1350,"height":2400,` +
	`"counts":{"like":3085,"displayView":"1.5w","displayLike":"3085","displayComment":"25"},` +
	`"workType":"multiple","liked":false,"musicName":"某首 BGM",` +
	`"author":{"id":"3xgqbnzwbmekmqm","name":"憨憨2.0","avatar":"https://p/a.jpg",` +
	`"living":false,"timestamp":1793154282067},` +
	`"type":"work","useVideoPlayer":false,` +
	`"imgUrls":["http://p3/0.webp","http://p3/1.webp"],` +
	`"imgSizes":[{"w":1080,"h":1920},{"w":1080,"h":1440}],` +
	`"playUrl":""}},"result":1}`

func TestParseLiveWork(t *testing.T) {
	work, err := ParseLiveWork([]byte(liveWorkPayload), "3x5sis96ki85stk")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if work.ID != "3x5sis96ki85stk" || work.Author.Name != "憨憨2.0" || work.Author.ID != "3xgqbnzwbmekmqm" {
		t.Fatalf("unexpected work %+v", work)
	}
	if work.Kind != "images" {
		t.Fatalf("kind = %q, want images", work.Kind)
	}
	if len(work.Images) != 2 || work.Images[0].URL != "http://p3/0.webp" {
		t.Fatalf("unexpected images %+v", work.Images)
	}
	if work.Images[0].Width != 1080 || work.Images[0].Height != 1920 {
		t.Fatalf("image sizes were not paired: %+v", work.Images[0])
	}
	if work.Images[1].Height != 1440 {
		t.Fatalf("second image size = %+v", work.Images[1])
	}
	if work.CoverURL != "https://p23.a.yximgs.com/cover.jpg" || work.MusicName != "某首 BGM" {
		t.Fatalf("unexpected media %+v", work)
	}
	if work.VideoURL != "" {
		t.Fatalf("an image set has no video url, got %q", work.VideoURL)
	}
	if work.Width != 1350 || work.Height != 2400 {
		t.Fatalf("dimensions = %dx%d", work.Width, work.Height)
	}
	// The display strings carry the shorthand; both forms must decode.
	if work.LikeCount != 3085 || work.ViewCount != 15000 || work.CommentCount != 25 {
		t.Fatalf("counts like=%d view=%d comment=%d", work.LikeCount, work.ViewCount, work.CommentCount)
	}
	if work.CreatedAtMS != 1793154282067 {
		t.Fatalf("created at = %d", work.CreatedAtMS)
	}
	if work.AspectRatio <= 0.5 || work.AspectRatio >= 0.6 {
		t.Fatalf("aspect ratio = %v", work.AspectRatio)
	}
	if work.URL != wwwOrigin+"/short-video/3x5sis96ki85stk" {
		t.Fatalf("url = %q", work.URL)
	}
}

// TestParseWorkDetailCapturesDetailFields covers the fields that sit on the
// detail node or under videoResource, which the first version dropped.
func TestParseWorkDetailCapturesDetailFields(t *testing.T) {
	// ParseWorkDetail takes the GraphQL data object, not the whole envelope.
	const response = `{"visionVideoDetail":{"status":1,"type":1,` +
		`"author":{"id":"3xau","name":"n","following":true,"livingInfo":{"living":true}},` +
		`"photo":{"id":"3xvid","caption":"c","photoUrl":"https://v/main.mp4",` +
		`"riskTagContent":null,` +
		`"videoResource":{` +
		`"h264":{"adaptationSet":[{"representation":[{"url":"https://v/h264.mp4","backupUrl":["https://b/h264.mp4"],"avgBitrate":1500}]}]},` +
		`"hevc":{"adaptationSet":[{"representation":[{"url":"https://v/hevc.mp4","avgBitrate":700}]}]}},` +
		`"manifest":{"adaptationSet":[{"representation":[{"url":"https://v/h264.mp4"}]}]}},` +
		`"tags":[{"type":"1","name":"卡点"}],` +
		`"danmakuSwitch":true,` +
		`"commentLimit":{"canAddComment":1}}}`

	work, err := ParseWorkDetail([]byte(response), "3xvid")
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if work.Kind != "video" {
		t.Fatalf("kind = %q, want video", work.Kind)
	}
	if !work.Author.Following || !work.Author.Living {
		t.Fatalf("author flags lost: %+v", work.Author)
	}
	if len(work.Tags) != 1 || work.Tags[0].Name != "卡点" || work.Tags[0].Type != "1" {
		t.Fatalf("tags = %+v", work.Tags)
	}
	if work.Danmaku == nil || !*work.Danmaku {
		t.Fatal("danmakuSwitch was not captured")
	}
	if work.CanComment == nil || !*work.CanComment {
		t.Fatal("commentLimit.canAddComment was not captured")
	}
	// videoResource is labelled per codec and duplicates of the same URL are
	// dropped, so the unlabelled manifest copy must not reappear.
	if len(work.Streams) != 2 {
		t.Fatalf("streams = %+v", work.Streams)
	}
	if work.Streams[0].Codec != "h264" || work.Streams[0].BackupURL != "https://b/h264.mp4" {
		t.Fatalf("first stream = %+v", work.Streams[0])
	}
	if work.Streams[1].Codec != "hevc" {
		t.Fatalf("second stream = %+v", work.Streams[1])
	}
}

func TestParseLiveWorkRejectsMismatchedID(t *testing.T) {
	if _, err := ParseLiveWork([]byte(liveWorkPayload), "3xother"); err == nil {
		t.Fatal("a mismatched id must be an error")
	}
}

// TestFetchWorkFallsBackToLive covers the two-source contract: the www endpoint
// refuses an image set, and the live one serves it.
func TestFetchWorkFallsBackToLive(t *testing.T) {
	var sawLive bool
	c := localClient(t, Config{Cookie: "kwfv1=FP"}, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/live_api/profile/feedbyid" {
			sawLive = true
			if got := r.URL.Query().Get("principalId"); got != "3xau" {
				t.Errorf("principalId = %q, want the ref eid", got)
			}
			if !strings.HasPrefix(r.URL.Query().Get("__NS_hxfalcon"), "HUDR_") {
				t.Error("the live endpoint must be signed")
			}
			io.WriteString(w, liveWorkPayload)
			return
		}
		io.WriteString(w, `{"data":{"visionVideoDetail":{"status":1040,"photo":null,"author":null}}}`)
	})

	work, err := c.FetchWork(context.Background(), WorkRef{ID: "3x5sis96ki85stk", EID: "3xau"})
	if err != nil {
		t.Fatalf("fetch work: %v", err)
	}
	if !sawLive {
		t.Fatal("the live endpoint must be tried after the www refusal")
	}
	if len(work.Images) != 2 {
		t.Fatalf("unexpected work %+v", work)
	}
}

func TestMediaURLsVideo(t *testing.T) {
	video := Work{
		VideoURL: "https://v/main.mp4",
		Streams: []StreamVariant{
			{URL: "https://v/low.mp4", AvgBitrate: 500},
			{URL: "https://v/high.mp4", AvgBitrate: 2000},
			{URL: "https://v/main.mp4", AvgBitrate: 1500}, // duplicate of VideoURL
		},
	}
	got := video.MediaURLs()
	want := []string{"https://v/main.mp4", "https://v/high.mp4", "https://v/low.mp4"}
	if len(got) != len(want) {
		t.Fatalf("urls = %v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("urls = %v, want %v", got, want)
		}
	}
}

func TestMediaURLsImages(t *testing.T) {
	work := Work{Images: []Image{{URL: "a"}, {URL: ""}, {URL: "b"}}}
	got := work.MediaURLs()
	if len(got) != 2 || got[0] != "a" || got[1] != "b" {
		t.Fatalf("urls = %v", got)
	}
}

func TestAllSearchWorksKeepsSessionID(t *testing.T) {
	calls := 0
	c := localClient(t, Config{Cookie: "kwfv1=FP"}, func(w http.ResponseWriter, r *http.Request) {
		calls++
		body, _ := io.ReadAll(r.Body)
		if calls == 1 {
			if !strings.Contains(string(body), `"page":"search"`) {
				t.Errorf("first page body = %s", body)
			}
			io.WriteString(w, `{"result":1,"pcursor":"1","searchSessionId":"S1",`+
				`"feeds":[{"photo":{"id":"a"},"author":{}}]}`)
			return
		}
		// The continuation must echo the session id from the first page.
		if !strings.Contains(string(body), `"searchSessionId":"S1"`) {
			t.Errorf("continuation body = %s", body)
		}
		io.WriteString(w, `{"result":1,"pcursor":"no_more","feeds":[{"photo":{"id":"b"},"author":{}}]}`)
	})

	works, err := c.AllSearchWorks(context.Background(), "美食", 0)
	if err != nil {
		t.Fatalf("all search works: %v", err)
	}
	if calls != 2 || len(works) != 2 || works[0].ID != "a" || works[1].ID != "b" {
		t.Fatalf("calls=%d works=%+v", calls, works)
	}
}

// TestParseLiveWorkNeedsAuthor pins code 21: the live endpoint matches
// principalId against the author, so a missing or wrong eid yields no work.
func TestParseLiveWorkNeedsAuthor(t *testing.T) {
	_, err := ParseLiveWork([]byte(`{"data":{"result":21}}`), "3x5sis96ki85stk")
	if !errors.Is(err, ErrWorkAuthorRequired) {
		t.Fatalf("want ErrWorkAuthorRequired, got %v", err)
	}
	if !strings.Contains(err.Error(), "eid") {
		t.Fatalf("the error should name the missing input: %v", err)
	}
}

// TestFetchWorkFallsBackOnLoginRequired covers a www cookie that cannot read the
// detail while the live endpoint still answers.
func TestFetchWorkFallsBackOnLoginRequired(t *testing.T) {
	c := localClient(t, Config{Cookie: "did=web_1"}, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/live_api/profile/feedbyid" {
			io.WriteString(w, liveWorkPayload)
			return
		}
		io.WriteString(w, `{"errors":[{"message":"login required"}],"data":null}`)
	})
	work, err := c.FetchWork(context.Background(), WorkRef{ID: "3x5sis96ki85stk", EID: "3xgqbnzwbmekmqm"})
	if err != nil {
		t.Fatalf("fetch work: %v", err)
	}
	if work.Kind != "images" {
		t.Fatalf("unexpected work %+v", work)
	}
}

// TestFetchWorkDoesNotFallBackOnRiskControl proves the policy: a challenge means
// stop, not "ask another endpoint".
func TestFetchWorkDoesNotFallBackOnRiskControl(t *testing.T) {
	liveCalls := 0
	c := localClient(t, Config{Cookie: "did=web_1"}, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/live_api/profile/feedbyid" {
			liveCalls++
			io.WriteString(w, liveWorkPayload)
			return
		}
		io.WriteString(w, `{"data":{"result":400002,"url":"https://captcha/x"}}`)
	})
	_, err := c.FetchWork(context.Background(), WorkRef{ID: "3xabc", EID: "3xau"})
	if !errors.Is(err, ErrRiskControl) {
		t.Fatalf("want ErrRiskControl, got %v", err)
	}
	if liveCalls != 0 {
		t.Fatalf("a challenge must not trigger a second endpoint, liveCalls=%d", liveCalls)
	}
}

func TestWorkDetailRejectsMismatchedID(t *testing.T) {
	// The detail page also loads a recommendation feed; answering with another
	// work must fail rather than silently returning the wrong video.
	c := localClient(t, Config{}, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"data":{"visionVideoDetail":{"status":1,"photo":{"id":"other"}}}}`)
	})
	if _, err := c.WorkDetail(context.Background(), "3xabc"); err == nil {
		t.Fatal("a mismatched id must be an error")
	}
}

func TestUserWorksSignsTheBody(t *testing.T) {
	var seenBody []byte
	c := localClient(t, Config{Cookie: "kwfv1=FP"}, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/v/profile/feed" {
			t.Errorf("unexpected path %s", r.URL.Path)
		}
		query := r.URL.Query()
		if !strings.HasPrefix(query.Get("__NS_hxfalcon"), "HUDR_") || query.Get("caver") != "2" {
			t.Errorf("profile/feed must be signed, query=%q", r.URL.RawQuery)
		}
		if r.Header.Get("Origin") != wwwOrigin {
			t.Errorf("Origin = %q", r.Header.Get("Origin"))
		}
		seenBody, _ = io.ReadAll(r.Body)
		io.WriteString(w, `{"result":1,"pcursor":"no_more","feeds":[`+
			`{"photo":{"id":"3x1","caption":"c","coverUrl":"https://c/1"},"author":{"id":"3xau","name":"n"}}]}`)
	})

	page, err := c.UserWorks(context.Background(), "3xau", "")
	if err != nil {
		t.Fatalf("user works: %v", err)
	}
	if len(page.Works) != 1 || page.Works[0].ID != "3x1" || page.Works[0].Author.ID != "3xau" {
		t.Fatalf("unexpected page %+v", page)
	}
	if page.HasMore {
		t.Fatal("no_more must not report more pages")
	}
	// Key order is part of the signature input, so the exact bytes matter.
	if got := string(seenBody); got != `{"user_id":"3xau","pcursor":"","page":"profile"}` {
		t.Fatalf("body = %s", got)
	}
}

func TestAllUserWorksStopsAtEnd(t *testing.T) {
	calls := 0
	c := localClient(t, Config{Cookie: "kwfv1=FP"}, func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls == 1 {
			io.WriteString(w, `{"result":1,"pcursor":"2","feeds":[{"photo":{"id":"a"},"author":{}}]}`)
			return
		}
		io.WriteString(w, `{"result":1,"pcursor":"no_more","feeds":[{"photo":{"id":"b"},"author":{}}]}`)
	})
	works, err := c.AllUserWorks(context.Background(), "3xau", 0)
	if err != nil {
		t.Fatalf("all works: %v", err)
	}
	if calls != 2 || len(works) != 2 {
		t.Fatalf("calls=%d works=%d", calls, len(works))
	}
}

func TestSearchWorksBodyShapes(t *testing.T) {
	var bodies []string
	c := localClient(t, Config{Cookie: "kwfv1=FP"}, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(body))
		if len(bodies) == 1 {
			io.WriteString(w, `{"result":1,"pcursor":"1","searchSessionId":"S1","feeds":[]}`)
			return
		}
		io.WriteString(w, `{"result":1,"pcursor":"no_more","feeds":[]}`)
	})

	first, err := c.SearchWorks(context.Background(), "美食", "", "")
	if err != nil {
		t.Fatalf("first page: %v", err)
	}
	if _, err := c.SearchWorks(context.Background(), "美食", first.Cursor, first.SessionID); err != nil {
		t.Fatalf("second page: %v", err)
	}
	if want := `{"keyword":"美食","page":"search","webPageArea":"","pcursor":""}`; bodies[0] != want {
		t.Fatalf("first body = %s", bodies[0])
	}
	if want := `{"keyword":"美食","pcursor":"1","searchSessionId":"S1"}`; bodies[1] != want {
		t.Fatalf("continuation body = %s", bodies[1])
	}
}

func TestHotFeedBodyShapes(t *testing.T) {
	var bodies []string
	var lengths []int64
	c := localClient(t, Config{Cookie: "kwfv1=FP"}, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		bodies = append(bodies, string(body))
		lengths = append(lengths, r.ContentLength)
		io.WriteString(w, `{"result":1,"pcursor":"1","feeds":[]}`)
	})

	if _, err := c.HotFeed(context.Background(), ""); err != nil {
		t.Fatalf("first page: %v", err)
	}
	if _, err := c.HotFeed(context.Background(), "1"); err != nil {
		t.Fatalf("continuation: %v", err)
	}
	if lengths[0] != 0 || bodies[0] != "" {
		t.Fatalf("first page must send a zero-length body, got len=%d body=%q", lengths[0], bodies[0])
	}
	if bodies[1] != "{}" {
		t.Fatalf("continuation body = %q, want {}", bodies[1])
	}
}

func TestCommentsPreferV2(t *testing.T) {
	c := localClient(t, Config{Cookie: "kwfv1=FP"}, func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `{"data":{"visionCommentList":{`+
			`"commentCount":99,"commentCountV2":2,"pcursor":"old","pcursorV2":"no_more",`+
			`"rootComments":[{"commentId":"old1"},{"commentId":"old2"}],`+
			`"rootCommentsV2":[{"commentId":"new1","content":"hi","likedCount":3,`+
			`"subCommentCount":1,"subComments":[{"commentId":"r1","content":"re"}]}]}}}`)
	})
	page, err := c.WorkComments(context.Background(), "3xabc", "")
	if err != nil {
		t.Fatalf("comments: %v", err)
	}
	if page.Total != 2 || page.Cursor != "no_more" || len(page.Comments) != 1 {
		t.Fatalf("unexpected page %+v", page)
	}
	comment := page.Comments[0]
	if comment.ID != "new1" || len(comment.Replies) != 1 || comment.Replies[0].ID != "r1" {
		t.Fatalf("unexpected comment %+v", comment)
	}
	if page.HasMore {
		t.Fatal("no_more must not report more pages")
	}
}

func TestGraphQLErrorIsNotRetried(t *testing.T) {
	calls := 0
	c := localClient(t, Config{Cookie: "kwfv1=FP", MaxRetries: 3}, func(w http.ResponseWriter, r *http.Request) {
		calls++
		io.WriteString(w, `{"errors":[{"message":"operation rejected"}],"data":null}`)
	})
	_, err := c.WorkDetail(context.Background(), "3xabc")
	var rejected *GraphQLError
	if !errors.As(err, &rejected) {
		t.Fatalf("want a GraphQLError, got %v", err)
	}
	if calls != 1 {
		t.Fatalf("a rejected operation must not be retried, calls=%d", calls)
	}
	if retryableError(err) {
		t.Fatal("GraphQLError must be classified as non-retryable")
	}
}

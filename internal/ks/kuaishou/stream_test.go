package kuaishou

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// Opt-in replay keeps private captures out of committed fixtures and test output.
func TestCapturedPage(t *testing.T) {
	path := os.Getenv("KUAISHOU_TEST_PAGE")
	if path == "" {
		t.Skip("set KUAISHOU_TEST_PAGE to replay a local HTML response")
	}
	body, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	roomURL := os.Getenv("KUAISHOU_TEST_ROOM_URL")
	if roomURL == "" {
		t.Fatal("set KUAISHOU_TEST_ROOM_URL to the captured room URL")
	}
	info, err := ParseLive(body, roomURL)
	if err != nil {
		t.Fatal(err)
	}
	stream, err := SelectStream(info, SelectionOptions{Quality: QualityAuto})
	if err != nil {
		t.Fatal(err)
	}
	if !stream.IsLive || stream.FLVURL == "" || stream.RecordURL != stream.FLVURL {
		t.Fatal("capture did not produce a live FLV stream")
	}
	t.Logf("capture parsed and Auto selected; variants=%d", len(info.FLVURLList))
}

func TestUndefinedStateValues(t *testing.T) {
	page := strings.Replace(livePage, `"gameInfo":null`, `"gameInfo":undefined,"optional":{"missing": undefined },"array":[undefined, undefined]`, 1)
	page = strings.Replace(page, "test anchor", `literal :undefined, \"undefined\" \\ undefined`, 1)
	page = strings.ReplaceAll(page, "token=test", "token=undefined")
	info, err := ParseLive([]byte(page), origin+"/u/test")
	if err != nil {
		t.Fatal(err)
	}
	if info.AnchorName != `literal :undefined, "undefined" \ undefined` {
		t.Fatalf("string content modified: %q", info.AnchorName)
	}
	stream, err := SelectStream(info, SelectionOptions{Quality: QualityAuto})
	if err != nil || !strings.HasSuffix(stream.FLVURL, "token=undefined") {
		t.Fatalf("stream URL modified or selection failed: err=%v", err)
	}
	for _, invalid := range []string{"undefinedName", "undefined()", "undefined + 1", "void 0", "NaN"} {
		page := strings.Replace(livePage, `"gameInfo":null`, `"gameInfo":`+invalid, 1)
		if _, err := ParseLive([]byte(page), origin+"/u/test"); err == nil {
			t.Fatalf("accepted unsupported JavaScript value %q", invalid)
		}
	}
}

const livePage = `<html><script>window.__INITIAL_STATE__ = {
  "room": {"author":{"name":"test anchor"},"liveStream":{"playUrls":{
    "h264":{"adaptationSet":{"representation":[
      {"url":"https://cdn.example/low.flv?token=test","bitrate":600},
      {"url":"https://cdn.example/high.flv?token=test","bitrate":5000},
      {"url":"https://cdn.example/mid.flv?token=test","bitrate":1800}
    ]}}
  }},"gameInfo":null}}
;(function(){var s;})();</script></html>`

func TestParseUserInfo(t *testing.T) {
	for _, tc := range []struct {
		body string
		live bool
		ok   bool
	}{
		{`{"data":{"result":1,"userInfo":{"name":"anchor","living":true}}}`, true, true},
		{`{"data":{"result":1,"userInfo":{"living":false}}}`, false, true},
		{`{"data":{"result":1,"userInfo":{"living":1}}}`, true, true},
		{`{"data":{"result":1,"userInfo":{"living":0}}}`, false, true},
		{`{"data":{"result":2,"userInfo":{"name":"anchor","living":false}}}`, false, false},
		{`{"data":{"result":1,"userInfo":{}}}`, false, false},
		{`{"data":{"result":1,"userInfo":{"living":"false"}}}`, false, false},
		{`{"data":{"result":1,"userInfo":{"living":null}}}`, false, false},
		{`{"data":{"userInfo":{"living":false}}}`, false, false},
		{`<html>login required</html>`, false, false},
	} {
		t.Run(tc.body, func(t *testing.T) {
			user, err := parseUserInfo([]byte(tc.body))
			if (err == nil) != tc.ok {
				t.Fatalf("user=%+v err=%v", user, err)
			}
			if tc.ok && (user == nil || user.IsLive == nil || *user.IsLive != tc.live) {
				t.Fatalf("user=%+v, want is_live=%v", user, tc.live)
			}
			if !tc.ok && user != nil && user.IsLive != nil {
				t.Fatalf("failed parse returned known live status: %+v", user)
			}
		})
	}
}

func TestParseLiveHTML(t *testing.T) {
	for _, tc := range []struct {
		name string
		html string
		ok   bool
	}{
		{"multiline H264", livePage, true},
		{"liveStream wrapper", strings.Replace(livePage, `"room":`, `"liveStream":`, 1), true},
		{"array", `window.__INITIAL_STATE__={"liveStream":{"playUrls":[{"adaptationSet":{"representation":[{"url":"https://cdn.example/live.flv"}]}}]},"author":{"name":"array anchor"}};`, true},
		{"escaped strings", strings.Replace(livePage, "test anchor", `a } ,\"gameInfo; \\ b`, 1), true},
		{"missing state", `<html>login</html>`, false},
		{"invalid JSON", `window.__INITIAL_STATE__=undefined;`, false},
		{"missing stream", `window.__INITIAL_STATE__={"errorType":{"title":"denied"}};`, false},
		{"null stream", `window.__INITIAL_STATE__={"liveStream":null};`, false},
		{"empty stream", `window.__INITIAL_STATE__={"liveStream":{}};`, false},
		{"missing playURLs", `window.__INITIAL_STATE__={"liveStream":{"id":"123"}};`, false},
		{"errorType", strings.Replace(livePage, `"gameInfo":null`, `"errorType":{"title":"denied"}`, 1), false},
		{"ambiguous rooms", `window.__INITIAL_STATE__=[{"liveStream":null},{"liveStream":null}];`, false},
		{"no adaptation", `window.__INITIAL_STATE__={"liveStream":{"playUrls":{"h264":{}}}};`, false},
		{"empty list", `window.__INITIAL_STATE__={"liveStream":{"playUrls":[{"adaptationSet":{"representation":[]}}]}};`, false},
		{"invalid URL", strings.ReplaceAll(livePage, "https://cdn.example/", "javascript:"), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info, err := ParseLive([]byte(tc.html), origin+"/u/123")
			if (err == nil) != tc.ok {
				t.Fatalf("info=%+v err=%v", info, err)
			}
			if tc.ok && (info.IsLive == nil || !*info.IsLive || len(info.FLVURLList) == 0) {
				t.Fatalf("expected live stream, got %+v", info)
			}
			if !tc.ok && info.IsLive != nil {
				t.Fatal("unknown state was reported as a known status")
			}
		})
	}
}

func TestParseLive(t *testing.T) {
	const state = `{"author":{"name":"anchor"},"liveStream":{"playUrls":[{"adaptationSet":{"representation":[{"url":"https://cdn.example/live.flv"}]}}]}}`
	for _, format := range []struct{ name, body string }{
		{"HTML", "<script>window.__INITIAL_STATE__=" + state + ";</script>"},
		{"JSON", state},
		{"array", "[" + state + "]"},
	} {
		for _, padding := range []struct{ name, prefix, suffix string }{
			{"plain", "", ""},
			{"whitespace", " \r\n\t", "\t\r\n "},
			{"BOM", "\xef\xbb\xbf \n", "\n "},
			{"whitespace and BOM", " \n\xef\xbb\xbf\t", "\t\n "},
		} {
			t.Run(format.name+"/"+padding.name, func(t *testing.T) {
				info, err := ParseLive([]byte(padding.prefix+format.body+padding.suffix), origin+"/u/test")
				if err != nil || info == nil || info.IsLive == nil || !*info.IsLive || info.AnchorName != "anchor" || len(info.FLVURLList) != 1 || info.FLVURLList[0].URL != "https://cdn.example/live.flv" {
					t.Fatalf("info=%+v err=%v", info, err)
				}
			})
		}
		t.Run(format.name+"/invalid room URL", func(t *testing.T) {
			info, err := ParseLive([]byte(format.body), "not-a-room-url")
			if err == nil || (info != nil && info.IsLive != nil) {
				t.Fatalf("expected unknown status and error: info=%+v err=%v", info, err)
			}
		})
	}
	for _, tc := range []struct {
		name string
		body []byte
	}{
		{"nil body", nil},
		{"null state", []byte("null")},
		{"null stream", []byte(`{"liveStream":null}`)},
		{"JSON trailing value", []byte(state + " {}")},
		{"JSON trailing BOM", []byte(state + "\xef\xbb\xbf")},
		{"oversized input", []byte(strings.Repeat(" ", (32<<20)+1))},
		{"array trailing script", []byte("[" + state + "];alert(1)")},
		{"JSON trailing HTML state", []byte(state + "<script>window.__INITIAL_STATE__=" + state + ";</script>")},
		{"array trailing HTML state", []byte("[" + state + "]<script>window.__INITIAL_STATE__=" + state + ";</script>")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info, err := ParseLive(tc.body, origin+"/u/test")
			if err == nil || (info != nil && info.IsLive != nil) {
				t.Fatalf("expected unknown status and error: info=%+v err=%v", info, err)
			}
		})
	}
}

func TestSelectStream(t *testing.T) {
	info, err := ParseLive([]byte(livePage), origin+"/u/123")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		quality Quality
		file    string
	}{
		{QualityAuto, "high"}, {QualityBlueRay, "high"}, {QualitySuper, "mid"},
		{QualityHigh, "mid"}, {QualityStandard, "low"}, {QualityUHD4K, "high"},
	} {
		t.Run(fmt.Sprint(tc.quality), func(t *testing.T) {
			stream, err := SelectStream(info, SelectionOptions{Quality: tc.quality})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(stream.FLVURL, "/"+tc.file+".flv") || stream.FLVURL != stream.RecordURL || !stream.IsLive || stream.Quality == nil || *stream.Quality != tc.quality || stream.SelectionMode != "legacy" || stream.QualityType != "" || stream.SelectedStream == nil || stream.SelectedStream.Quality != nil {
				t.Fatalf("unexpected selection: %+v", stream)
			}
			if stream.RequestedCodec != "auto" || stream.Fallback != (tc.quality == QualityUHD4K) || (stream.FallbackReason != "") != stream.Fallback {
				t.Fatalf("unexpected legacy fallback metadata: %+v", stream)
			}
		})
	}
	if !strings.Contains(info.FLVURLList[0].URL, "/low.flv") {
		t.Fatal("selection mutated input order")
	}
	for _, quality := range []Quality{-1, 6, 100} {
		if _, err := SelectStream(info, SelectionOptions{Quality: quality}); err == nil {
			t.Fatalf("accepted unsupported legacy quality %d", quality)
		}
	}
	// No bitrate matches Standard's threshold: select the lowest available bitrate.
	info.FLVURLList = info.FLVURLList[1:]
	stream, err := SelectStream(info, SelectionOptions{Quality: QualityStandard})
	if err != nil || !strings.Contains(stream.FLVURL, "/mid.flv") {
		t.Fatalf("fallback stream=%+v err=%v", stream, err)
	}
	for i := range info.FLVURLList {
		info.FLVURLList[i].Bitrate = nil
	}
	for _, tc := range []struct {
		quality Quality
		file    string
	}{{QualityAuto, "mid"}, {QualityBlueRay, "mid"}, {QualitySuper, "mid"}, {QualityHigh, "high"}, {QualityStandard, "high"}} {
		stream, err := SelectStream(info, SelectionOptions{Quality: tc.quality})
		if err != nil || !strings.Contains(stream.FLVURL, "/"+tc.file+".flv") {
			t.Fatalf("index fallback quality=%d stream=%+v err=%v", tc.quality, stream, err)
		}
	}
}

func TestSelectInvalidAndOffline(t *testing.T) {
	on, off := true, false
	bitrate := 1000.0
	for i, info := range []*LiveInfo{
		nil, {}, {IsLive: &on},
		{IsLive: &on, FLVURLList: []Variant{{URL: "bad"}}},
		{IsLive: &on, FLVURLList: []Variant{{URL: "https://cdn.example/a", Bitrate: &bitrate}, {URL: "https://cdn.example/b"}}},
	} {
		t.Run(fmt.Sprint(i), func(t *testing.T) {
			if _, err := SelectStream(info, SelectionOptions{Quality: QualityAuto}); err == nil {
				t.Fatal("expected error")
			}
		})
	}
	stream, err := SelectStream(&LiveInfo{IsLive: &off, AnchorName: "offline"}, SelectionOptions{Quality: QualityAuto})
	if err != nil || stream.IsLive || stream.FLVURL != "" || stream.AnchorName != "offline" {
		t.Fatalf("stream=%+v err=%v", stream, err)
	}
}

func TestStrictLegacySelectionMetadata(t *testing.T) {
	on := true
	low, mid, high := 1000.0, 2000.0, 4000.0
	aboveOldCeiling := 2000000.0
	lowLevel, highLevel := 30, 490
	for _, tc := range []struct {
		name     string
		variants []Variant
		want     []int
	}{
		{"bitrate thresholds", []Variant{{Bitrate: &mid}, {Bitrate: &aboveOldCeiling}, {Bitrate: &low}, {Bitrate: &high}}, []int{1, 2, 0, 3, 1, -1}},
		{"tied bitrate first source", []Variant{{Bitrate: &mid}, {Bitrate: &mid, DefaultSelect: true}}, []int{0, 0, 0, 0, 0, -1}},
		{"reverse index", []Variant{{}, {}, {}}, []int{2, 0, 1, 2, 2, -1}},
		{"reverse index clamps", []Variant{{}}, []int{0, 0, 0, 0, 0, -1}},
		{"complete level", []Variant{{Level: &highLevel}, {Level: &lowLevel}}, []int{0, -1, -1, -1, 0, -1}},
		{"partial level", []Variant{{Level: &highLevel}, {}}, []int{-1, -1, -1, -1, -1, -1}},
		{"mixed bitrate despite complete level", []Variant{{Bitrate: &high, Level: &highLevel}, {Level: &lowLevel}}, []int{-1, -1, -1, -1, -1, -1}},
	} {
		for q, want := range tc.want {
			t.Run(fmt.Sprintf("%s/%d", tc.name, q), func(t *testing.T) {
				for i := range tc.variants {
					tc.variants[i].URL = fmt.Sprintf("https://cdn.example/%d.flv", i)
				}
				selected, err := selectStream(&LiveInfo{IsLive: &on, FLVURLList: tc.variants}, SelectionOptions{Quality: Quality(q)})
				if want < 0 {
					if err == nil {
						t.Fatalf("expected legacy selection error, got %+v", selected)
					}
					return
				}
				if err != nil || selected.FLVURL != tc.variants[want].URL || selected.SelectionMode != "legacy" || selected.Quality == nil || *selected.Quality != Quality(q) || selected.SelectedStream == nil || selected.SelectedStream.Quality != nil || selected.QualityType != "" {
					t.Fatalf("selected=%+v err=%v", selected, err)
				}
			})
		}
	}
}

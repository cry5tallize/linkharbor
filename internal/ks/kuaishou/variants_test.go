package kuaishou

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"
)

func multiCodecFixture(t *testing.T) []byte {
	t.Helper()
	body, err := os.ReadFile("testdata/multicodec.json")
	if err != nil {
		t.Fatal(err)
	}
	return body
}

func TestAllCodecsAndMetadata(t *testing.T) {
	body := multiCodecFixture(t)
	info, err := ParseLive(body, origin+"/u/synthetic")
	if err != nil {
		t.Fatal(err)
	}
	if info.IsLive == nil || !*info.IsLive || info.AnchorName != "broadcaster" || len(info.FLVURLList) != 10 || len(info.Warnings) != 0 {
		t.Fatalf("wrong room or missing variants: %+v", info)
	}
	if info.Poster != "https://images.example/live-cover.jpg?token=undefined" || info.M3U8URL != "https://cdn.example/avc-standard.m3u8?token=undefined&x=1" {
		t.Fatal("poster or HLS lost or taken from unrelated metadata")
	}
	labels := []string{"STANDARD", "HIGH", "SUPER", "BLUE_RAY", "UHD_4K"}
	levels := []int{30, 50, 70, 130, 490}
	bitrates := []float64{1000, 2000, 4000, 8000, 32000}
	names := []string{"\u9ad8\u6e05", "\u8d85\u6e05", "\u84dd\u5149 4M", "\u84dd\u5149 \u8d28\u81fb", "4K"}
	shortNames := []string{"\u9ad8\u6e05", "\u8d85\u6e05", "4M", "\u8d28\u81fb", "4K"}
	for i, v := range info.FLVURLList {
		index := i % 5
		if v.Codec != "h264" && v.Codec != "hevc" || v.Name != names[index] || v.ShortName != shortNames[index] || v.QualityType != labels[index] || v.ID == nil || *v.ID != index || v.Level == nil || *v.Level != levels[index] || v.Bitrate == nil || *v.Bitrate != bitrates[index] || v.Quality == nil || *v.Quality != Quality(index+1) || !v.EnableAdaptive || v.Hidden {
			t.Fatalf("metadata lost: %+v", v)
		}
		if (v.QualityType == "HIGH") != v.DefaultSelect {
			t.Fatal("defaultSelect not preserved")
		}
	}
	// Object key ordering, pretty/minified JSON, escaped slashes and unicode do
	// not change extraction; the synthetic query string must survive byte-for-byte.
	var state any
	if err := json.Unmarshal(body, &state); err != nil {
		t.Fatal(err)
	}
	compact, err := json.Marshal(state)
	if err != nil {
		t.Fatal(err)
	}
	for _, encoded := range [][]byte{body, compact, []byte(strings.ReplaceAll(string(compact), "/", `\u002F`))} {
		page := append([]byte("<script>window.__INITIAL_STATE__="), encoded...)
		page = append(page, []byte(";(function(){var s;})();</script>")...)
		parsed, err := ParseLive(page, info.LiveURL)
		if err != nil || !reflect.DeepEqual(parsed, info) {
			t.Fatalf("encoding changed result: %v", err)
		}
	}
	for _, suffix := range []string{"{}", ";alert(1)", " garbage"} {
		if _, err := ParseLive(append(append([]byte(nil), body...), suffix...), info.LiveURL); err == nil {
			t.Fatal("accepted trailing data")
		}
	}
}

func TestCodecQualityMatrix(t *testing.T) {
	info, err := ParseLive(multiCodecFixture(t), origin+"/u/synthetic")
	if err != nil {
		t.Fatal(err)
	}
	before, _ := json.Marshal(info)
	for _, c := range []struct{ input, want string }{
		{"h264", "h264"}, {"hevc", "hevc"}, {"h265", "hevc"}, {"auto", "hevc"},
		{"", "hevc"}, {" AVC ", "h264"}, {"H264", "h264"}, {" HEVC ", "hevc"}, {"H265", "hevc"}, {"AUTO", "hevc"},
	} {
		for _, q := range []struct {
			quality Quality
			actual  string
			bitrate float64
		}{
			{QualityAuto, "UHD_4K", 32000}, {QualityStandard, "STANDARD", 1000},
			{QualityHigh, "HIGH", 2000}, {QualitySuper, "SUPER", 4000},
			{QualityBlueRay, "BLUE_RAY", 8000}, {QualityUHD4K, "UHD_4K", 32000},
		} {
			t.Run(fmt.Sprintf("%s/%d", c.input, q.quality), func(t *testing.T) {
				selected, err := SelectStream(info, SelectionOptions{Codec: c.input, Quality: q.quality})
				if err != nil {
					t.Fatal(err)
				}
				v := selected.SelectedStream
				requestedCodec := normalizeCodec(c.input)
				if requestedCodec == "" {
					requestedCodec = "auto"
				}
				if selected.RequestedCodec != requestedCodec || selected.Fallback || selected.FallbackReason != "" {
					t.Fatalf("exact match claimed fallback or lost requested codec: %+v", selected)
				}
				actualQuality := q.quality
				if actualQuality == QualityAuto {
					actualQuality = QualityUHD4K
				}
				if selected.Codec != c.want || selected.Quality == nil || *selected.Quality != q.quality || selected.SelectionMode != "platform" || selected.QualityType != q.actual || v == nil || v.Quality == nil || *v.Quality != actualQuality || v.Bitrate == nil || *v.Bitrate != q.bitrate || selected.Poster != info.Poster || selected.M3U8URL != "" {
					t.Fatalf("wrong selection: %+v", selected)
				}
				encoded, err := json.Marshal(selected)
				if err != nil {
					t.Fatal(err)
				}
				var output map[string]any
				if err := json.Unmarshal(encoded, &output); err != nil {
					t.Fatal(err)
				}
				if output["quality"] != float64(q.quality) || output["quality_type"] != q.actual || output["selection_mode"] != "platform" || output["requested_codec"] != requestedCodec || output["fallback"] != false {
					t.Fatalf("request enum or actual label misrepresented: %s", encoded)
				}
				if _, exists := output["fallback_reason"]; exists {
					t.Fatalf("exact match emitted fallback reason: %s", encoded)
				}
			})
		}
	}
	after, _ := json.Marshal(info)
	if string(before) != string(after) {
		t.Fatal("selection modified candidates")
	}
	hls, err := SelectStream(info, SelectionOptions{Format: "hls"})
	if err != nil || hls.Poster != info.Poster || hls.RecordURL != info.M3U8URL || hls.Codec != "" || hls.Quality != nil || hls.QualityType != "" || hls.SelectedStream != nil {
		t.Fatalf("HLS metadata misrepresented: %+v err=%v", hls, err)
	}
}

func TestCodecFallbackAndPartialBranches(t *testing.T) {
	base := string(multiCodecFixture(t))
	for _, tc := range []struct {
		name, body string
		count      int
		codec      string
		warning    bool
	}{
		{"HEVC preferred to unknown", strings.Replace(base, `"h264":`, `"unused":`, 1), 10, "hevc", false},
		{"H265 alias", strings.ReplaceAll(base, `"hevc":`, `"h265":`), 10, "hevc", false},
		{"broken branch", strings.Replace(base, `"playUrls": {`, `"playUrls": {"broken":null,`, 1), 10, "hevc", true},
		{"invalid URL", strings.Replace(base, "https://cdn.example/avc-high.flv", "javascript:bad", 1), 9, "hevc", true},
		{"bad metadata", strings.Replace(base, `"bitrate": 1000`, `"bitrate": {}`, 1), 9, "hevc", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			info, err := ParseLive([]byte(tc.body), origin+"/u/synthetic")
			if err != nil || len(info.FLVURLList) != tc.count || (len(info.Warnings) > 0) != tc.warning {
				t.Fatalf("variants=%d warnings=%v err=%v", len(info.FLVURLList), info.Warnings, err)
			}
			selected, err := SelectStream(info, SelectionOptions{Quality: QualityAuto})
			if err != nil || selected.Codec != tc.codec || selected.QualityType != "UHD_4K" {
				t.Fatalf("selection=%+v err=%v", selected, err)
			}
		})
	}
	// All entries in a legacy array are retained without inventing their codec.
	body := `{"liveStream":{"playUrls":[{"adaptationSet":{"representation":[{"url":"https://cdn.example/a"}]}},{"codec":"h265","adaptationSet":{"representation":[{"url":"https://cdn.example/b"}]}}]}}`
	info, err := ParseLive([]byte(body), origin+"/u/synthetic")
	if err != nil || len(info.FLVURLList) != 2 || info.FLVURLList[0].Codec != "" || info.FLVURLList[1].Codec != "hevc" {
		t.Fatalf("info=%+v err=%v", info, err)
	}
	selected, err := SelectStream(info, SelectionOptions{Codec: "h264"})
	if err != nil || selected.Codec != "hevc" || selected.RequestedCodec != "h264" || !selected.Fallback || selected.FallbackReason == "" || selected.RecordURL != "https://cdn.example/b" {
		t.Fatalf("missing H264 did not select actual HEVC: %+v err=%v", selected, err)
	}
}

func TestRoomStatusAndSelection(t *testing.T) {
	base := multiCodecFixture(t)
	if _, err := ParseLive(base, origin+"/u/wrong-room"); err == nil {
		t.Fatal("single mismatched room accepted")
	}
	if _, err := ParseLive(base, "not-a-room-url"); err == nil {
		t.Fatal("invalid room URL accepted")
	}
	var state map[string]any
	if err := json.Unmarshal(base, &state); err != nil {
		t.Fatal(err)
	}
	store := state["liveroom"].(map[string]any)
	room := store["playList"].([]any)[0].(map[string]any)
	// Recommendation streams outside liveroom must not make the real room ambiguous.
	state["recommendation"] = map[string]any{"liveStream": nil}
	stateBody, _ := json.Marshal(state)
	if _, err := ParseLive(stateBody, origin+"/u/synthetic"); err != nil {
		t.Fatal(err)
	}
	store["playList"] = append(store["playList"].([]any), map[string]any{"liveStream": nil, "author": map[string]any{"id": "other"}})
	stateBody, _ = json.Marshal(state)
	if _, err := ParseLive(stateBody, origin+"/u/synthetic"); err != nil {
		t.Fatal(err)
	}
	if _, err := ParseLive(stateBody, origin+"/u/missing"); err == nil {
		t.Fatal("ambiguous playlist silently selected a different room")
	}
	room["isLiving"] = false
	stateBody, _ = json.Marshal(state)
	info, err := ParseLive(stateBody, origin+"/u/synthetic")
	if err != nil || info.IsLive == nil || *info.IsLive || info.Poster == "" || len(info.FLVURLList) != 0 || info.M3U8URL != "" {
		t.Fatalf("stale URLs leaked from offline room: %+v err=%v", info, err)
	}
	room["isLiving"] = "false"
	stateBody, _ = json.Marshal(state)
	if _, err := ParseLive(stateBody, origin+"/u/synthetic"); err == nil {
		t.Fatal("invalid live status accepted")
	}
	room["isLiving"] = true
	live := room["liveStream"].(map[string]any)
	delete(live, "playUrls")
	stateBody, _ = json.Marshal(state)
	info, err = ParseLive(stateBody, origin+"/u/synthetic")
	if err != nil || info.IsLive == nil || !*info.IsLive || info.M3U8URL == "" {
		t.Fatalf("HLS-only room rejected: %v", err)
	}
	if _, err := SelectStream(info, SelectionOptions{Quality: QualityAuto}); err == nil {
		t.Fatal("HLS mislabeled as FLV")
	}
}

func TestAutoCodecMatchesExactQuality(t *testing.T) {
	body := strings.Replace(string(multiCodecFixture(t)), `"qualityType": "BLUE_RAY"`, `"qualityType": "SUPER"`, 1)
	info, err := ParseLive([]byte(body), origin+"/u/synthetic")
	if err != nil {
		t.Fatal(err)
	}
	selected, err := SelectStream(info, SelectionOptions{Codec: "auto", Quality: QualityBlueRay})
	if err != nil || selected.Codec != "hevc" || selected.QualityType != "BLUE_RAY" {
		t.Fatalf("auto missed available exact quality: %+v err=%v", selected, err)
	}
	selected, err = SelectStream(info, SelectionOptions{Codec: "h264", Quality: QualityBlueRay})
	if err != nil || selected.Codec != "hevc" || selected.QualityType != "BLUE_RAY" || selected.Quality == nil || *selected.Quality != QualityBlueRay || selected.RequestedCodec != "h264" || !selected.Fallback {
		t.Fatalf("explicit codec did not fall back at the same quality: %+v err=%v", selected, err)
	}
	if !strings.Contains(selected.FallbackReason, "h264") || !strings.Contains(selected.FallbackReason, "4") || strings.Contains(selected.FallbackReason, "https://") {
		t.Fatalf("fallback explanation lost request or leaked URL: %q", selected.FallbackReason)
	}
}

func TestOfflineRoomWithoutStream(t *testing.T) {
	for _, body := range []string{
		`{"liveroom":{"playList":[{"author":{"id":"synthetic","name":"anchor"},"isLiving":false}]}}`,
		`{"room":{"author":{"id":"synthetic","name":"anchor"},"isLiving":false}}`,
	} {
		info, err := ParseLive([]byte(body), origin+"/u/synthetic")
		if err != nil || info.IsLive == nil || *info.IsLive || info.AnchorName != "anchor" || len(info.FLVURLList) != 0 || info.M3U8URL != "" {
			t.Fatalf("info=%+v err=%v", info, err)
		}
		if _, err := ParseLive([]byte(body), origin+"/u/wrong"); err == nil {
			t.Fatal("accepted mismatched offline room")
		}
		if _, err := ParseLive([]byte(strings.Replace(body, `"isLiving":false`, `"isLiving":true`, 1)), origin+"/u/synthetic"); err == nil {
			t.Fatal("accepted live room without streams")
		}
	}
}

func TestNoBitrateUsesLevelNotOrder(t *testing.T) {
	on := true
	low, high := 30, 130
	info := &LiveInfo{IsLive: &on, FLVURLList: []Variant{
		{Codec: "h264", URL: "https://cdn.example/high", QualityType: "BLUE_RAY", Level: &high},
		{Codec: "h264", URL: "https://cdn.example/low", QualityType: "STANDARD", Level: &low},
	}}
	selected, err := SelectStream(info, SelectionOptions{Quality: QualityAuto})
	if err != nil || selected.QualityType != "BLUE_RAY" {
		t.Fatalf("highest level not selected: %+v err=%v", selected, err)
	}
	selected, err = SelectStream(info, SelectionOptions{Quality: QualityStandard})
	if err != nil || selected.QualityType != "STANDARD" {
		t.Fatalf("exact selection failed: %v", err)
	}
}

func TestStrictPlatformSelectionRules(t *testing.T) {
	for _, tc := range []struct {
		name, representations string
		quality               Quality
		want                  string
	}{
		{"exact label beats bitrate", `{"url":"https://cdn.example/exact","qualityType":"HIGH","bitrate":9000},{"url":"https://cdn.example/threshold","qualityType":"STANDARD","bitrate":2000}`, QualityHigh, "exact"},
		{"exact label without bitrate", `{"url":"https://cdn.example/exact","qualityType":"SUPER"},{"url":"https://cdn.example/other","qualityType":"HIGH","bitrate":4000}`, QualitySuper, "exact"},
		{"first source wins", `{"url":"https://cdn.example/first?x=1&token=undefined","qualityType":"HIGH","bitrate":1000,"level":30},{"url":"https://cdn.example/second","qualityType":"HIGH","bitrate":9000,"level":490}`, QualityHigh, "first?x=1&token=undefined"},
		{"case insensitive label", `{"url":"https://cdn.example/exact","qualityType":"bLuE_rAy"}`, QualityBlueRay, "exact"},
		{"bitrate precedes level and label", `{"url":"https://cdn.example/bitrate","qualityType":"STANDARD","level":30,"bitrate":32000},{"url":"https://cdn.example/other","qualityType":"UHD_4K","level":490,"bitrate":1000,"defaultSelect":true}`, QualityAuto, "bitrate"},
		{"complete bitrate after partial level", `{"url":"https://cdn.example/bitrate","qualityType":"HIGH","bitrate":9000},{"url":"https://cdn.example/other","qualityType":"UHD_4K","bitrate":1000,"level":490}`, QualityAuto, "bitrate"},
		{"known labels after partial bitrate", `{"url":"https://cdn.example/other","qualityType":"HIGH","bitrate":9000,"defaultSelect":true},{"url":"https://cdn.example/4k","qualityType":"UHD_4K"}`, QualityAuto, "4k"},
		{"known labels without metadata", `{"url":"https://cdn.example/4k","qualityType":"UHD_4K"},{"url":"https://cdn.example/other","qualityType":"BLUE_RAY","defaultSelect":true}`, QualityAuto, "4k"},
		{"level tie without bitrate keeps first source", `{"url":"https://cdn.example/first","qualityType":"STANDARD","level":490},{"url":"https://cdn.example/second","qualityType":"UHD_4K","level":490,"defaultSelect":true}`, QualityAuto, "first"},
		{"bitrate tie keeps first source", `{"url":"https://cdn.example/first","qualityType":"STANDARD","bitrate":1000,"level":30},{"url":"https://cdn.example/second","qualityType":"UHD_4K","bitrate":1000,"level":490,"defaultSelect":true}`, QualityAuto, "first"},
		{"label tie keeps first source", `{"url":"https://cdn.example/first","qualityType":"UHD_4K"},{"url":"https://cdn.example/second","qualityType":"UHD_4K","bitrate":32000,"defaultSelect":true}`, QualityAuto, "first"},
		{"auto ignores unlabeled", `{"url":"https://cdn.example/unlabeled","bitrate":32000,"level":490},{"url":"https://cdn.example/labeled","qualityType":"STANDARD","bitrate":1000,"level":30}`, QualityAuto, "labeled"},
		{"partial labels never fallback", `{"url":"https://cdn.example/labeled","qualityType":"STANDARD","bitrate":1000},{"url":"https://cdn.example/unlabeled","bitrate":2000}`, QualityHigh, ""},
		{"unknown labels never fallback", `{"url":"https://cdn.example/unknown","qualityType":"FUTURE","bitrate":2000},{"url":"https://cdn.example/unlabeled","bitrate":1000}`, QualityHigh, ""},
		{"unknown no metadata is not legacy", `{"url":"https://cdn.example/unknown","qualityType":"FUTURE"},{"url":"https://cdn.example/unlabeled"}`, QualityAuto, ""},
		{"unknown prevents label ranking", `{"url":"https://cdn.example/known","qualityType":"UHD_4K"},{"url":"https://cdn.example/unknown","qualityType":"FUTURE","defaultSelect":true}`, QualityAuto, ""},
		{"unknown with complete level", `{"url":"https://cdn.example/unknown","qualityType":"FUTURE","level":900},{"url":"https://cdn.example/known","qualityType":"UHD_4K","level":490}`, QualityAuto, "unknown"},
		{"unknown with complete bitrate", `{"url":"https://cdn.example/unknown","qualityType":"FUTURE","bitrate":64000},{"url":"https://cdn.example/known","qualityType":"UHD_4K","bitrate":32000}`, QualityAuto, "unknown"},
		{"partial metrics unreliable", `{"url":"https://cdn.example/unknown","qualityType":"FUTURE","level":900},{"url":"https://cdn.example/known","qualityType":"UHD_4K","bitrate":32000}`, QualityAuto, ""},
		{"4K is not a platform label alias", `{"url":"https://cdn.example/unknown","qualityType":"4K","bitrate":32000,"level":490}`, QualityUHD4K, ""},
		{"missing 4K", `{"url":"https://cdn.example/blue","qualityType":"BLUE_RAY","bitrate":32000}`, QualityUHD4K, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			body := `{"liveStream":{"playUrls":{"h264":{"adaptationSet":{"representation":[` + tc.representations + `]}}}}}`
			info, err := ParseLive([]byte(body), origin+"/u/synthetic")
			if err != nil {
				t.Fatal(err)
			}
			before, err := json.Marshal(info)
			if err != nil {
				t.Fatal(err)
			}
			selected, err := selectStream(info, SelectionOptions{Quality: tc.quality})
			after, marshalErr := json.Marshal(info)
			if marshalErr != nil || string(before) != string(after) {
				t.Fatal("selection mutated source order or metadata")
			}
			if tc.want == "" {
				if err == nil {
					t.Fatalf("expected strict selection error, got %+v", selected)
				}
				return
			}
			if err != nil || selected.FLVURL != "https://cdn.example/"+tc.want || selected.RecordURL != selected.FLVURL || selected.SelectionMode != "platform" || selected.Quality == nil || *selected.Quality != tc.quality {
				t.Fatalf("selected=%+v err=%v", selected, err)
			}
			for _, v := range info.FLVURLList {
				if v.URL == selected.FLVURL && (!reflect.DeepEqual(selected.SelectedStream, &v) || selected.QualityType != v.QualityType) {
					t.Fatalf("selected metadata changed: %+v", selected)
				}
			}
		})
	}
}

func TestStrictPlatformCodecScopeAndPriority(t *testing.T) {
	on := true
	for _, tc := range []struct {
		name     string
		variants []Variant
		options  SelectionOptions
		want     string
		mode     string
	}{
		{"exact before preferred codec", []Variant{{Codec: "h264", QualityType: "HIGH"}, {Codec: "hevc", QualityType: "UHD_4K"}}, SelectionOptions{Quality: QualityUHD4K}, "hevc", "platform"},
		{"auto codec before highest label", []Variant{{Codec: "hevc", QualityType: "STANDARD"}, {Codec: "h264", QualityType: "UHD_4K"}}, SelectionOptions{}, "hevc", "platform"},
		{"unlabeled preferred codec ignored", []Variant{{Codec: "h264"}, {Codec: "hevc", QualityType: "HIGH"}}, SelectionOptions{}, "hevc", "platform"},
		{"global labels forbid legacy", []Variant{{Codec: "h264"}, {Codec: "hevc", QualityType: "HIGH"}}, SelectionOptions{Quality: QualityStandard}, "", ""},
		{"unknown global label forbids legacy", []Variant{{Codec: "h264"}, {Codec: "hevc", QualityType: "FUTURE"}}, SelectionOptions{}, "", ""},
		{"unreliable preferred codec errors", []Variant{{Codec: "hevc", QualityType: "FUTURE"}, {Codec: "h264", QualityType: "UHD_4K"}}, SelectionOptions{}, "", ""},
		{"explicit codec scopes mode", []Variant{{Codec: "h264"}, {Codec: "hevc", QualityType: "HIGH"}}, SelectionOptions{Codec: "h264", Quality: QualityStandard}, "h264", "legacy"},
		{"hevc before unnamed", []Variant{{QualityType: "HIGH"}, {Codec: "hevc", QualityType: "HIGH"}}, SelectionOptions{Quality: QualityHigh}, "hevc", "platform"},
		{"unnamed before unknown codec", []Variant{{Codec: "av1", QualityType: "HIGH"}, {QualityType: "HIGH"}}, SelectionOptions{Quality: QualityHigh}, "", "platform"},
		{"unknown codecs lexical order", []Variant{{Codec: "vp9", QualityType: "HIGH"}, {Codec: "av1", QualityType: "HIGH"}}, SelectionOptions{}, "av1", "platform"},
		{"explicit codec never falls back", []Variant{{Codec: "h264", QualityType: "HIGH"}, {Codec: "hevc", QualityType: "UHD_4K"}}, SelectionOptions{Codec: "h264", Quality: QualityUHD4K}, "", ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			for i := range tc.variants {
				tc.variants[i].URL = fmt.Sprintf("https://cdn.example/source-%d.flv", i)
			}
			selected, err := selectStream(&LiveInfo{IsLive: &on, FLVURLList: tc.variants}, tc.options)
			if tc.mode == "" {
				if err == nil {
					t.Fatalf("expected error, got %+v", selected)
				}
				return
			}
			if err != nil || selected.Codec != tc.want || selected.SelectionMode != tc.mode {
				t.Fatalf("selected=%+v err=%v", selected, err)
			}
		})
	}
}

func TestDefaultCodecAndHighestBitrate(t *testing.T) {
	for _, codec := range []string{"hevc", "h265", "h264"} {
		for _, labeled := range []bool{true, false} {
			t.Run(fmt.Sprintf("%s/labeled=%t", codec, labeled), func(t *testing.T) {
				label := ""
				if labeled {
					label = `,"qualityType":"HIGH"`
				}
				branch := fmt.Sprintf(`%q:{"adaptationSet":{"representation":[
					{"url":"https://cdn.example/low","bitrate":1000,"level":490%s},
					{"url":"https://cdn.example/high","bitrate":8000,"level":30%s}
				]}}`, codec, label, label)
				if codec != "h264" {
					branch += fmt.Sprintf(`,"h264":{"adaptationSet":{"representation":[{"url":"https://cdn.example/avc","bitrate":32000%s}]}}`, label)
				}
				info, err := ParseLive([]byte(`{"liveStream":{"playUrls":{`+branch+`}}}`), origin+"/u/test")
				if err != nil {
					t.Fatal(err)
				}
				for _, options := range []SelectionOptions{{}, {Codec: "auto"}, {Codec: codec}} {
					stream, err := SelectStream(info, options)
					if err != nil || stream.Codec != normalizeCodec(codec) || stream.RecordURL != "https://cdn.example/high" {
						t.Fatalf("options=%+v stream=%+v err=%v", options, stream, err)
					}
				}
			})
		}
	}
}

func TestQualityMetadataJSON(t *testing.T) {
	for _, tc := range []struct {
		label string
		want  int
	}{
		{"STANDARD", 1}, {"high", 2}, {"SuPeR", 3}, {"blue_ray", 4}, {"uhd_4k", 5}, {"4K", -1}, {"FUTURE", -1}, {"", -1},
	} {
		t.Run(tc.label, func(t *testing.T) {
			body := fmt.Sprintf(`{"liveStream":{"playUrls":{"h264":{"adaptationSet":{"representation":[{"url":"https://cdn.example/test.flv","qualityType":%q,"name":"original name","shortName":"original short","bitrate":1234,"level":77,"id":9}]}}}}}`, tc.label)
			info, err := ParseLive([]byte(body), origin+"/u/synthetic")
			if err != nil || len(info.FLVURLList) != 1 || len(info.Warnings) != 0 {
				t.Fatalf("info=%+v err=%v", info, err)
			}
			v := info.FLVURLList[0]
			if v.QualityType != tc.label || v.Name != "original name" || v.ShortName != "original short" || v.Bitrate == nil || *v.Bitrate != 1234 || v.Level == nil || *v.Level != 77 || v.ID == nil || *v.ID != 9 {
				t.Fatalf("raw metadata changed: %+v", v)
			}
			if (v.Quality == nil) != (tc.want == -1) || (tc.want != -1 && int(*v.Quality) != tc.want) {
				t.Fatalf("wrong mapped quality: %+v", v)
			}
			selected, err := SelectStream(info, SelectionOptions{})
			if err != nil || selected.Quality == nil || *selected.Quality != QualityAuto || selected.QualityType != tc.label || !reflect.DeepEqual(selected.SelectedStream, &v) {
				t.Fatalf("selected=%+v err=%v", selected, err)
			}
			encoded, err := json.Marshal(selected)
			if err != nil {
				t.Fatal(err)
			}
			var output map[string]any
			if err := json.Unmarshal(encoded, &output); err != nil {
				t.Fatal(err)
			}
			mode := "platform"
			if tc.label == "" {
				mode = "legacy"
			}
			if output["quality"] != float64(0) || output["selection_mode"] != mode {
				t.Fatalf("Auto zero omitted or mode lost: %s", encoded)
			}
			actual := output["selected_stream"].(map[string]any)["quality"]
			if (tc.want == -1 && actual != nil) || (tc.want != -1 && actual != float64(tc.want)) {
				t.Fatalf("actual quality must be absent/null or numeric: %s", encoded)
			}
		})
	}
}

func TestQualityEnumAndHLSRestrictions(t *testing.T) {
	if reflect.TypeOf(QualityAuto).Kind() != reflect.Int {
		t.Fatal("Quality must have underlying type int")
	}
	for want, quality := range []Quality{QualityAuto, QualityStandard, QualityHigh, QualitySuper, QualityBlueRay, QualityUHD4K} {
		if int(quality) != want {
			t.Fatalf("quality constant=%d, want %d", quality, want)
		}
	}
	info, err := ParseLive(multiCodecFixture(t), origin+"/u/synthetic")
	if err != nil {
		t.Fatal(err)
	}
	for _, format := range []string{"flv", "hls"} {
		for _, quality := range []Quality{-1, 6, 100} {
			if _, err := SelectStream(info, SelectionOptions{Quality: quality, Format: format}); err == nil {
				t.Fatalf("accepted invalid enum %d for %s", quality, format)
			}
		}
	}
	for _, codec := range []string{"", "auto", "AUTO", "h264", "h265", "av1"} {
		for _, quality := range []Quality{QualityAuto, QualityStandard, QualityHigh, QualitySuper, QualityBlueRay, QualityUHD4K} {
			t.Run(fmt.Sprintf("hls/%s/%d", codec, quality), func(t *testing.T) {
				selected, err := SelectStream(info, SelectionOptions{Quality: quality, Codec: codec, Format: "hls"})
				allowed := quality == QualityAuto && (codec == "" || strings.EqualFold(codec, "auto"))
				if !allowed {
					if err == nil {
						t.Fatalf("HLS accepted unsupported options: %+v", selected)
					}
					return
				}
				if err != nil || selected.Format != "hls" || selected.RecordURL != info.M3U8URL || selected.M3U8URL != info.M3U8URL || selected.FLVURL != "" || selected.Codec != "" || selected.Quality != nil || selected.QualityType != "" || selected.SelectedStream != nil {
					t.Fatalf("HLS fabricated metadata: %+v err=%v", selected, err)
				}
			})
		}
	}
}

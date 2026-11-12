package douyin

import (
	"strings"
	"testing"
)

func TestSM3Vectors(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"abc", "66c7f0f462eeedd9d1f2d46bdc10e4e24167c4875cf2f7a2297da02b8f4ba8e0"},
		{strings.Repeat("abcd", 16), "debe9ff92275b8a138604889c18e5a4d6fdb70e5387e5765293dcba39c0c5732"},
	}
	for _, tc := range cases {
		if got := sm3Hex([]byte(tc.in)); got != tc.want {
			t.Fatalf("SM3(%q) = %s, want %s", tc.in, got, tc.want)
		}
	}
}

func fixedRandSeq() []float64 {
	out := make([]float64, 80)
	for i := range out {
		out[i] = float64(i+1) / 100.0
	}
	return out
}

func TestABogusGolden(t *testing.T) {
	signer := NewABogusSigner(
		WithABogusCounter(2),
		WithABogusNowMillis(1720000000000),
		WithABogusRandSeq(fixedRandSeq()),
		WithABogusUA(defaultUA),
		WithABogusGeo([8]int{2560, 1215, 2560, 1392, 2560, 1392, 2560, 1440}),
	)

	cases := []struct {
		name  string
		query string
		want  string
	}{
		{
			"detail-like",
			"device_platform=webapp&aid=6383&channel=channel_pc_web&aweme_id=7433523124836060416&request_source=600&origin_type=video_page&pc_client_type=1&version_code=190500&version_name=19.5.0&round_trip_time=50&webid=7376449060384935209&uifid=TESTUIFID&msToken=TESTMSTOKEN",
			"x64VDFWwmoWcPd/tmKOaClrUjHjMrs8y6BToR7HlCOq1YZ0bvbYrYPcAaxqLbMEvZWBsiKV7KnsMYfVcF07sZe9pwmpDumXWk4I5VXXo01wXYzvQLqfFCu8otJeYWOvEYAKyJAUl1tQc2EC4gpakUdA9CAkJ4mJpOrrjdnRaE9tDgMG9PNqOuOtDx7zqdj==",
		},
		{
			"post-like",
			"device_platform=webapp&aid=6383&channel=channel_pc_web&sec_user_id=MS4wLjABAAAA_TEST&max_cursor=0&count=18",
			"x64VDFWwmoWcPd/tmKOaClrUjHjMrs8yUBToS7ZlCxolYZ0GvbYrYPcAaxqLbMEvZWBsiKV7KnsMYfVcF07sZe9pwmpDumXWk4I5VXXo01wXYzvQLqfFCu8otJeYWOvEYAKyJAUl1tQc2EC4gpakUdA9CAkJ4mJpOrrjdnRaE9tDgMG9PNqOuOtDx7zqAE==",
		},
		{
			"empty-value",
			"device_platform=webapp&aid=6383&channel=channel_pc_web&sec_user_id=MS4wLjABAAAA_TEST&whale_cut_token=&cut_version=1",
			"x64VDFWwmoWcPd/tmKOaClrUjHjMrs8y8BToWwFlCOoaYZ0GvbYrYPcAaxqLbMEvZWBsiKV7KnsMYfVcF07sZe9pwmpDumXWk4I5VXXo01wXYzvQLqfFCu8otJeYWOvEYAKyJAUl1tQc2EC4gpakUdA9CAkJ4mJpOrrjdnRaE9tDgMG9PNqOuOtDx7zqgf==",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := signer.SignQuery(tc.query, "", "www.douyin.com"); got != tc.want {
				t.Fatalf("a_bogus mismatch\n got: %s\nwant: %s", got, tc.want)
			}
		})
	}
}

func TestSecSDKGolden(t *testing.T) {
	raw := "https://www.douyin.com/aweme/v1/web/aweme/detail/?device_platform=webapp&aid=6383&aweme_id=123&msToken=abc"
	ts, sig, query := SecSDKSign(raw, 1720000000, "TESTUIFID")
	if ts != 1720000000 {
		t.Fatalf("ts = %d", ts)
	}
	if sig != "8b4457b3326804064325590dccd72c0a" {
		t.Fatalf("sig = %s", sig)
	}
	wantQuery := "device_platform=webapp&aid=6383&aweme_id=123&msToken=abc&uifid=TESTUIFID&timestamp=1720000000"
	if query != wantQuery {
		t.Fatalf("query = %s, want %s", query, wantQuery)
	}
	wantURL := raw + "&uifid=TESTUIFID&timestamp=1720000000&x-secsdk-web-signature=8b4457b3326804064325590dccd72c0a"
	if got := SignURL(raw, 1720000000, "TESTUIFID"); got != wantURL {
		t.Fatalf("SignURL = %s, want %s", got, wantURL)
	}
}

func TestCanonicalQuery(t *testing.T) {
	cases := map[string]string{
		"a+b=%7E":     "a b=~",
		"x=a;b":       "x=a%3Bb",
		"x=100%":      "x=100%25",
		"flag":        "flag=",
		"a b=1":       "a b=1",
		"x=a b":       "x=a%20b",
		"x=%E4%B8%AD": "x=%E4%B8%AD",
	}
	for in, want := range cases {
		if got := canonicalQuery(in); got != want {
			t.Fatalf("canonicalQuery(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestCookieOrderAndRawToken(t *testing.T) {
	c := ParseCookies("a=1; UIFID=u; sessionid=s; z=9")
	if got, want := c.String(), "UIFID=u; sessionid=s; a=1; z=9"; got != want {
		t.Fatalf("cookie order = %q, want %q", got, want)
	}

	raw := ParseCookies("a=1; douyin.com")
	if got, want := raw.String(), "a=1; douyin.com"; got != want {
		t.Fatalf("raw token = %q, want %q", got, want)
	}
}

func TestParamsUpdatePreservesPosition(t *testing.T) {
	p := NewParams(DefaultFingerprint())
	p.Add("device_platform", "webapp")
	p.Add("aid", "6383")
	p.Add("channel", "channel_pc_web")
	p.Add("publish_video_strategy_type", "2")
	p.WithPlatform("0", "", "")

	got := p.String()
	if !strings.HasPrefix(got, "device_platform=webapp&aid=6383&channel=channel_pc_web&publish_video_strategy_type=2&update_version_code=170400&") {
		t.Fatalf("unexpected param order: %s", got)
	}
}

func TestQuoteSafe(t *testing.T) {
	if got, want := quoteSafe("a b/c?d=e&f"), "a%20b%2Fc%3Fd%3De%26f"; got != want {
		t.Fatalf("quoteSafe = %q, want %q", got, want)
	}
}

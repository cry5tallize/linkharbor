package site

import (
	"strings"
	"testing"
)

func TestDetect(t *testing.T) {
	for name, testCase := range map[string]struct {
		input string
		want  Platform
	}{
		"小红书 note page":     {"https://www.xiaohongshu.com/explore/5f44c5840000000001008baa", XHS},
		"小红书 share domain":  {"https://xhslink.com/a/test", XHS},
		"小红书 bare id":       {"5f44c5840000000001008baa", XHS},
		"快手 work page":      {"https://www.kuaishou.com/short-video/3x5sis96ki85stk", Kuaishou},
		"快手 live work page": {"https://live.kuaishou.com/u/3xgqbnzwbmekmqm/3x5sis96ki85stk", Kuaishou},
		"快手 live profile":   {"https://live.kuaishou.com/profile/3xgqbnzwbmekmqm", Kuaishou},
		"快手 share domain":   {"https://v.kuaishou.com/AbCdEf", Kuaishou},
		"快手 bare id":        {"3x5sis96ki85stk", Kuaishou},
		"快手短 id 不够长":        {"3xabc", Unknown},
		"其它站点":              {"https://example.test/explore/5f44c5840000000001008baa", Unknown},
		"带凭据的链接":            {"https://user:pw@www.kuaishou.com/short-video/3x5sis96ki85stk", Unknown},
		"纯中文":               {"这是一段文案", Unknown},
		"空":                 {"", Unknown},
		"24 位但不是十六进制":       {"zzzzzzzzzzzzzzzzzzzzzzzz", Kuaishou},
	} {
		if got := Detect(testCase.input); got != testCase.want {
			t.Fatalf("%s: got %v, want %v", name, got, testCase.want)
		}
	}
}

func TestValidNoteID(t *testing.T) {
	for name, testCase := range map[string]struct {
		id   string
		want bool
	}{
		"小红书":   {"5f44c5840000000001008baa", true},
		"小红书大写": {"5F44C5840000000001008BAA", true},
		"快手":    {"3x5sis96ki85stk", true},
		"快手带横线": {"3x-AbC_123", true},
		"太短":    {"3xabc", false},
		"空":     {"", false},
		"含空白":   {"3x5sis 96ki85", false},
		"含中文":   {"快手作品", false},
		"超长":    {strings.Repeat("a", 129), false},
	} {
		if got := ValidNoteID(testCase.id); got != testCase.want {
			t.Fatalf("%s: got %v, want %v", name, got, testCase.want)
		}
	}
}

// TestKuaishouWorkURLKeepsTheAuthor pins the one link shape that carries the eid:
// the live single-work endpoint matches it against the work's author and refuses
// an image set without it, so a reference that has one must not be flattened into
// a bare /short-video/<id> link.
func TestKuaishouWorkURLKeepsTheAuthor(t *testing.T) {
	for name, testCase := range map[string]struct {
		id, eid string
		want    string
	}{
		"带作者":  {"3x5sis96ki85stk", "3xgqbnzwbmekmqm", "https://live.kuaishou.com/u/3xgqbnzwbmekmqm/3x5sis96ki85stk"},
		"没有作者": {"3x5sis96ki85stk", "", "https://www.kuaishou.com/short-video/3x5sis96ki85stk"},
		"空 ID": {"", "3xgqbnzwbmekmqm", ""},
	} {
		got := KuaishouWorkURL(testCase.id, testCase.eid)
		if got != testCase.want {
			t.Fatalf("%s: got %q, want %q", name, got, testCase.want)
		}
		if got == "" {
			continue
		}
		// The app parses these links again, so they have to round-trip: still the
		// same platform, and still a work rather than its author.
		if platform := Detect(got); platform != Kuaishou {
			t.Fatalf("%s: %q is not recognised as a kuaishou link", name, got)
		}
		if _, author, ok := AuthorRef(got); ok {
			t.Fatalf("%s: %q must stay a work link, but it reads as author %q", name, got, author)
		}
	}
}

func TestAuthorRef(t *testing.T) {
	for name, testCase := range map[string]struct {
		input    string
		platform Platform
		id       string
		ok       bool
	}{
		"小红书 profile": {"https://www.xiaohongshu.com/user/profile/5f44c5840000000001008baa", XHS, "5f44c5840000000001008baa", true},
		"小红书裸 ID":     {"5F44C5840000000001008BAA", XHS, "5f44c5840000000001008baa", true},
		"快手 profile":  {"https://www.kuaishou.com/profile/3xgqbnzwbmekmqm", Kuaishou, "3xgqbnzwbmekmqm", true},
		"快手直播站资料页":    {"https://live.kuaishou.com/profile/3xgqbnzwbmekmqm", Kuaishou, "3xgqbnzwbmekmqm", true},
		"快手直播作者页":     {"https://live.kuaishou.com/u/3xgqbnzwbmekmqm", Kuaishou, "3xgqbnzwbmekmqm", true},
		"快手裸作者 ID":    {"3xgqbnzwbmekmqm", Kuaishou, "3xgqbnzwbmekmqm", true},
		"快手作品链接":      {"https://live.kuaishou.com/u/3xgqbnzwbmekmqm/3x5sis96ki85stk", Unknown, "", false},
		"小红书笔记页":      {"https://www.xiaohongshu.com/explore/5f44c5840000000001008baa", Unknown, "", false},
		"其它站点":        {"https://example.test/profile/3xgqbnzwbmekmqm", Unknown, "", false},
		"纯文字":         {"随便一段文字", Unknown, "", false},
		"空":           {"", Unknown, "", false},
	} {
		platform, id, ok := AuthorRef(testCase.input)
		if ok != testCase.ok {
			t.Fatalf("%s: ok = %v, want %v", name, ok, testCase.ok)
		}
		if ok && (platform != testCase.platform || id != testCase.id) {
			t.Fatalf("%s: got %v %q, want %v %q", name, platform, id, testCase.platform, testCase.id)
		}
	}
}

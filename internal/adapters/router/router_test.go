package router

import (
	"strings"
	"testing"

	"github.com/cry5tallize/xhs_spider_desktop/internal/adapters/ks"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
	"github.com/cry5tallize/xhs_spider_desktop/internal/xhsapi"
)

func TestResolvePicksThePlatform(t *testing.T) {
	for name, testCase := range map[string]struct {
		input string
		want  site.Platform
		id    string
		bad   bool
	}{
		"小红书 note page":     {"https://www.xiaohongshu.com/explore/5f44c5840000000001008baa?xsec_token=t", site.XHS, "5f44c5840000000001008baa", false},
		"小红书 bare id":       {"5f44c5840000000001008baa", site.XHS, "5f44c5840000000001008baa", false},
		"快手 work page":      {"https://www.kuaishou.com/short-video/3x5sis96ki85stk", site.Kuaishou, "3x5sis96ki85stk", false},
		"快手 live work page": {"https://live.kuaishou.com/u/3xgqbnzwbmekmqm/3x5sis96ki85stk", site.Kuaishou, "3x5sis96ki85stk", false},
		"快手 bare id":        {"3x5sis96ki85stk", site.Kuaishou, "3x5sis96ki85stk", false},
		"其它站点":              {"https://example.test/short-video/3x5sis96ki85stk", site.Unknown, "", true},
		"纯文字":               {"随便一段文字", site.Unknown, "", true},
		"快手短链要等批量解析":        {"https://v.kuaishou.com/AbCdEf", site.Kuaishou, "", true},
		"用户名不是作品":           {"https://live.kuaishou.com/u/3xgqbnzwbmekmqm", site.Unknown, "", true},
	} {
		platform, ref, err := (Router{}).Resolve(testCase.input)
		if testCase.bad {
			if err == nil {
				t.Fatalf("%s: want an error, got %+v", name, ref)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if platform != testCase.want || ref.ID != testCase.id {
			t.Fatalf("%s: got %v %q, want %v %q", name, platform, ref.ID, testCase.want, testCase.id)
		}
	}
}

// TestResolveKeepsXHSAccessParameters guards the token the XHS detail endpoint
// requires; dropping it silently turns every parse into a permission error.
func TestResolveKeepsXHSAccessParameters(t *testing.T) {
	_, ref, err := (Router{}).Resolve("https://www.xiaohongshu.com/explore/5f44c5840000000001008baa?xsec_token=private&xsec_source=pc_user")
	if err != nil {
		t.Fatal(err)
	}
	if ref.Token != "private" || ref.Source != "pc_user" {
		t.Fatalf("access parameters lost: %+v", ref)
	}
}

// TestResolveKeepsTheKuaishouAuthorEID guards the input an image set needs: the
// live single-work endpoint matches the author against the request, and only the
// three-segment /u/<eid>/<photoId> link names it.
func TestResolveKeepsTheKuaishouAuthorEID(t *testing.T) {
	platform, ref, err := (Router{}).Resolve("https://live.kuaishou.com/u/3xgqbnzwbmekmqm/3x5sis96ki85stk")
	if err != nil {
		t.Fatal(err)
	}
	if platform != site.Kuaishou || ref.ID != "3x5sis96ki85stk" || ref.EID != "3xgqbnzwbmekmqm" {
		t.Fatalf("the author eid must survive resolution: %v %+v", platform, ref)
	}

	_, plain, err := (Router{}).Resolve("https://www.kuaishou.com/short-video/3x5sis96ki85stk")
	if err != nil {
		t.Fatal(err)
	}
	if plain.EID != "" {
		t.Fatalf("a bare work page names no author: %+v", plain)
	}
}

func TestResolveUserPicksThePlatform(t *testing.T) {
	for name, testCase := range map[string]struct {
		input string
		want  site.Platform
		id    string
		bad   bool
	}{
		"小红书 profile": {"https://www.xiaohongshu.com/user/profile/5f44c5840000000001008baa", site.XHS, "5f44c5840000000001008baa", false},
		"快手 profile":  {"https://www.kuaishou.com/profile/3xgqbnzwbmekmqm", site.Kuaishou, "3xgqbnzwbmekmqm", false},
		"快手直播站资料页":    {"https://live.kuaishou.com/profile/3xgqbnzwbmekmqm", site.Kuaishou, "3xgqbnzwbmekmqm", false},
		"快手直播作者页":     {"https://live.kuaishou.com/u/3xgqbnzwbmekmqm", site.Kuaishou, "3xgqbnzwbmekmqm", false},
		"快手裸作者 ID":    {"3xgqbnzwbmekmqm", site.Kuaishou, "3xgqbnzwbmekmqm", false},
		"快手作品链接不是作者":  {"https://live.kuaishou.com/u/3xgqbnzwbmekmqm/3x5sis96ki85stk", site.Kuaishou, "", true},
		"其它站点":        {"https://example.test/profile/3xgqbnzwbmekmqm", site.Unknown, "", true},
	} {
		platform, ref, err := (Router{}).ResolveUser(testCase.input)
		if testCase.bad {
			if err == nil {
				t.Fatalf("%s: want an error, got %+v", name, ref)
			}
			continue
		}
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if platform != testCase.want || ref.ID != testCase.id {
			t.Fatalf("%s: got %v %q, want %v %q", name, platform, ref.ID, testCase.want, testCase.id)
		}
	}
}

func TestExpandURLWithoutAnAdapterFailsCleanly(t *testing.T) {
	if _, err := (Router{}).ExpandURL(t.Context(), site.Kuaishou, "https://v.kuaishou.com/AbCdEf"); err == nil {
		t.Fatal("a router without an expander must report instead of panicking")
	}
}

// TestExpandURLPassesAuthorPagesThrough guards the shared entry point: the author
// path calls ExpandURL too, and an author page is not a work share link.
func TestExpandURLPassesAuthorPagesThrough(t *testing.T) {
	router := Router{Expander: ks.NewExpander(ks.Settings{})}
	for _, input := range []string{
		"https://www.kuaishou.com/profile/3xgqbnzwbmekmqm",
		"https://live.kuaishou.com/u/3xgqbnzwbmekmqm",
	} {
		got, err := router.ExpandURL(t.Context(), site.Kuaishou, input)
		if err != nil {
			t.Fatalf("%s: %v", input, err)
		}
		if got != input {
			t.Fatalf("%s: an author page must pass through, got %q", input, got)
		}
	}
}

func TestResolveRejectsUnknownPlatformFetch(t *testing.T) {
	_, err := (Router{}).FetchNote(t.Context(), "account", site.Unknown, xhsapi.NoteRef{ID: "x"})
	if err == nil {
		t.Fatal("an unknown platform must fail instead of calling an adapter")
	}
	if !strings.Contains(err.Error(), "暂不支持") {
		t.Fatalf("unexpected message: %v", err)
	}
}

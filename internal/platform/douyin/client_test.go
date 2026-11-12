package douyin

import (
	"errors"
	"strings"
	"testing"
)

func TestNewRequiresCookie(t *testing.T) {
	if _, err := New(Config{}); !errors.Is(err, ErrEmptyCookie) {
		t.Fatalf("New(empty cookie) error = %v, want ErrEmptyCookie", err)
	}
}

func TestParseAwemeID(t *testing.T) {
	id, referer, err := ParseAwemeID("https://www.douyin.com/video/7433523124836060416?foo=1")
	if err != nil || id != "7433523124836060416" {
		t.Fatalf("id=%q err=%v", id, err)
	}
	if referer != "https://www.douyin.com/video/7433523124836060416" {
		t.Fatalf("referer=%q", referer)
	}

	id, _, err = ParseAwemeID("https://www.douyin.com/user/MS4wLjABAAAA?modal_id=123456")
	if err != nil || id != "123456" {
		t.Fatalf("modal id=%q err=%v", id, err)
	}

	id, _, err = ParseAwemeID("https://www.douyin.com/note/987654")
	if err != nil || id != "987654" {
		t.Fatalf("note id=%q err=%v", id, err)
	}
}

func TestSecUserIDFromURL(t *testing.T) {
	got := SecUserIDFromURL("https://www.douyin.com/user/MS4wLjABAAAA_TEST?from_tab_name=main")
	if got != "MS4wLjABAAAA_TEST" {
		t.Fatalf("sec_user_id = %q", got)
	}
}

func TestBuildGETHeadersOrder(t *testing.T) {
	h := BuildGETHeaders(DefaultFingerprint(), "https://www.douyin.com/user/X", "UIFID")
	want := []string{
		"user-agent", "accept", "sec-ch-ua", "sec-ch-ua-mobile", "sec-ch-ua-platform",
		"accept-language", "priority", "sec-fetch-dest", "sec-fetch-mode",
		"sec-fetch-site", "referer", "uifid",
	}
	got := h.Names()
	if len(got) != len(want) {
		t.Fatalf("header count = %d, want %d (%v)", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("header[%d] = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestPrepareCookie(t *testing.T) {
	c := ParseCookies("msToken=old; a=1")
	c.prepare()
	if c.Get("msToken") != "" {
		t.Fatal("msToken should be removed from the cookie")
	}
	if c.Get("s_v_web_id") == "" || !strings.HasPrefix(c.Get("s_v_web_id"), "verify_") {
		t.Fatalf("s_v_web_id = %q", c.Get("s_v_web_id"))
	}
	if c.Get("UIFID") != "" {
		t.Fatal("prepare must not invent UIFID")
	}
}

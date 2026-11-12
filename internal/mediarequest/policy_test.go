package mediarequest

import "testing"

func TestMediaPolicyUsesDomainBoundaries(t *testing.T) {
	p := Policy{DouyinUserAgent: "SDK fingerprint"}
	for host, want := range map[string]string{"v.douyinvod.com": "https://www.douyin.com/", "P.DOUYINPIC.COM": "https://www.douyin.com/", "v.kwaicdn.com": "https://www.kuaishou.com/", "douyinvod.com.evil.test": "https://www.xiaohongshu.com/"} {
		if got := Referer(host); got != want {
			t.Fatal(host, got, want)
		}
	}
	if p.UserAgent("v.douyinvod.com") != "SDK fingerprint" || p.UserAgent("cdn.kwaicdn.com") == "SDK fingerprint" {
		t.Fatal("platform UA leaked")
	}
}

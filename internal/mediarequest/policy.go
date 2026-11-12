// Package mediarequest defines public CDN request headers. Credentials never
// belong on these requests; the policy is shared by downloads and cover fetches.
package mediarequest

import "strings"

type Policy struct{ DouyinUserAgent string }

func IsDouyinCDN(host string) bool {
	host = strings.ToLower(host)
	for _, domain := range []string{"douyinvod.com", "douyinpic.com", "douyincdn.com", "byteimg.com", "ibytedtos.com", "amemv.com"} {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return true
		}
	}
	return false
}
func Referer(host string) string {
	if IsDouyinCDN(host) {
		return "https://www.douyin.com/"
	}
	host = strings.ToLower(host)
	for _, domain := range []string{"kwaicdn.com", "yximgs.com", "kwimgs.com", "kuaishou.com", "chenzhongtech.com"} {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return "https://www.kuaishou.com/"
		}
	}
	return "https://www.xiaohongshu.com/"
}
func (p Policy) UserAgent(host string) string {
	if IsDouyinCDN(host) && p.DouyinUserAgent != "" {
		return p.DouyinUserAgent
	}
	return "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/152.0.0.0 Safari/537.36"
}

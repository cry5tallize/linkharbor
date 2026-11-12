package douyin

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/cry5tallize/linkharbor/internal/modules/site"
)

type Expander struct {
	client    *http.Client
	transport *http.Transport
}

func NewExpander() *Expander {
	t := http.DefaultTransport.(*http.Transport).Clone()
	return &Expander{transport: t, client: &http.Client{Transport: t, Timeout: 15 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}}
}
func (e *Expander) Close() error { e.transport.CloseIdleConnections(); return nil }
func (e *Expander) Expand(ctx context.Context, input string) (string, error) {
	if _, err := site.DouyinWorkID(input); err == nil {
		return input, nil
	}
	if _, ok := site.DouyinAuthorID(input); ok {
		return input, nil
	}
	if !site.IsDouyinShortURL(input) {
		return "", errors.New("请输入抖音作品或用户主页链接")
	}
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	seen := map[string]bool{}
	for step := 0; step <= 5; step++ {
		u, err := url.Parse(input)
		if err != nil || u.User != nil || u.Scheme != "https" || u.Port() != "" && u.Port() != "443" {
			return "", errors.New("抖音短链跳转地址无效")
		}
		switch strings.ToLower(u.Hostname()) {
		case "www.douyin.com", "douyin.com", "v.douyin.com":
		default:
			return "", errors.New("抖音短链跳转到未知站点")
		}
		if _, err := site.DouyinWorkID(input); err == nil {
			return input, nil
		}
		if _, ok := site.DouyinAuthorID(input); ok {
			return "", errors.New("分享链接指向用户主页，请复制完整用户主页链接")
		}
		if seen[input] || step == 5 {
			return "", errors.New("抖音短链跳转循环或超过 5 次")
		}
		seen[input] = true
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, input, nil)
		if err != nil {
			return "", errors.New("抖音短链无效")
		}
		req.Header.Set("User-Agent", "Mozilla/5.0")
		response, err := e.client.Do(req)
		if err != nil {
			return "", errors.New("抖音短链展开失败，请检查网络或链接")
		}
		response.Body.Close()
		if response.StatusCode < 300 || response.StatusCode >= 400 {
			return "", errors.New("抖音短链没有返回有效作品跳转")
		}
		next, err := response.Location()
		if err != nil {
			return "", errors.New("抖音短链缺少跳转地址")
		}
		input = next.String()
	}
	return "", errors.New("抖音短链无法展开")
}

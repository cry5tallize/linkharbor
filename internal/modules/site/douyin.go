package site

import (
	"errors"
	"net/url"
	"regexp"
	"strings"
)

var douyinWorkID = regexp.MustCompile(`^[0-9]{6,32}$`)
var douyinUserID = regexp.MustCompile(`^MS4w[A-Za-z0-9_-]{2,124}$`)

func ValidDouyinUserID(id string) bool { return douyinUserID.MatchString(id) }

func douyinURL(input string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(input))
	if err != nil || u == nil || u.User != nil || u.Scheme != "https" || u.Port() != "" && u.Port() != "443" {
		return nil, errors.New("请输入有效的抖音 HTTPS 链接")
	}
	switch strings.ToLower(u.Hostname()) {
	case "douyin.com", "www.douyin.com", "v.douyin.com":
		return u, nil
	}
	return nil, errors.New("请输入抖音链接")
}

func DouyinWorkID(input string) (string, error) {
	u, err := douyinURL(input)
	if err != nil {
		return "", err
	}
	if strings.EqualFold(u.Hostname(), "v.douyin.com") {
		return "", errors.New("抖音分享短链需要先展开")
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) == 2 && (parts[0] == "video" || parts[0] == "note" || parts[0] == "slides") && douyinWorkID.MatchString(parts[1]) {
		return parts[1], nil
	}
	if id := u.Query().Get("modal_id"); douyinWorkID.MatchString(id) && (u.Path == "" || u.Path == "/" || len(parts) == 2 && parts[0] == "user" && ValidDouyinUserID(parts[1])) {
		return id, nil
	}
	return "", errors.New("抖音链接中没有有效的作品 ID")
}

func DouyinAuthorID(input string) (string, bool) {
	u, err := douyinURL(input)
	if err != nil || strings.EqualFold(u.Hostname(), "v.douyin.com") || u.Query().Has("modal_id") {
		return "", false
	}
	parts := strings.Split(strings.Trim(u.Path, "/"), "/")
	if len(parts) == 2 && parts[0] == "user" && ValidDouyinUserID(parts[1]) {
		return parts[1], true
	}
	return "", false
}

func DouyinWorkURL(id string) string {
	if !douyinWorkID.MatchString(id) {
		return ""
	}
	return "https://www.douyin.com/video/" + id
}
func DouyinUserURL(id string) string {
	if !ValidDouyinUserID(id) {
		return ""
	}
	return "https://www.douyin.com/user/" + id
}
func IsDouyinShortURL(input string) bool {
	u, e := douyinURL(input)
	return e == nil && strings.EqualFold(u.Hostname(), "v.douyin.com") && strings.Trim(u.Path, "/") != ""
}

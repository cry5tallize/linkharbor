package douyin

import (
	"crypto/md5"
	"encoding/hex"
	"net/url"
	"strconv"
	"strings"
	"time"
)

func nowUnix() int64 { return time.Now().Unix() }

const websignConst = "A96D855A08C0A9707F8BEF0D9A527E4E"

// ProtectedPaths lists the endpoints that must carry
// x-secsdk-web-signature.  Only the read endpoints needed by this SDK are
// included; the slice is exported so callers can add their own paths.
var ProtectedPaths = map[string]bool{
	"/aweme/v1/web/aweme/detail/":         true,
	"/aweme/v1/web/aweme/post/":           true,
	"/aweme/v1/web/aweme/favorite/":       true,
	"/aweme/v1/web/aweme/listcollection/": true,
	"/aweme/v1/web/mix/aweme/":            true,
	"/aweme/v1/web/tab/feed/":             true,
	"/aweme/v1/web/mix/list/":             true,
	"/aweme/v1/web/music/aweme/":          true,
	"/aweme/v1/web/music/list/":           true,
	"/aweme/v1/web/mix/detail/":           true,
	"/aweme/v1/web/mix/listcollection/":   true,
	"/aweme/v1/web/music/detail/":         true,
	"/aweme/v1/web/collects/list/":        true,
	"/aweme/v1/web/collects/video/list/":  true,
}

// SecSDKSign computes x-secsdk-web-signature for a URL.
//
// It returns the timestamp, the 32-byte lowercase hex signature and the
// canonical query that must actually be sent.  The upstream service validates
// the signature against the query it receives, so callers must send
// signedQuery (SignURL does this for them).
func SecSDKSign(rawURL string, ts int64, uifid string) (int64, string, string) {
	if ts == 0 {
		ts = nowUnix()
	}
	_, rawQuery := splitTimestampSignature(rawURL)
	canon := canonicalQuery(rawQuery)

	names := make([]string, 0)
	for _, pair := range strings.Split(canon, "&") {
		if pair == "" {
			continue
		}
		name, _, _ := strings.Cut(pair, "=")
		names = append(names, name)
	}
	if uifid != "" && !containsString(names, "uifid") {
		if canon != "" {
			canon += "&uifid=" + encodeComponent(uifid)
		} else {
			canon = "uifid=" + encodeComponent(uifid)
		}
	}

	signedQuery := "timestamp=" + strconv.FormatInt(ts, 10)
	if canon != "" {
		signedQuery = canon + "&" + signedQuery
	}

	uifidValue := ""
	for _, pair := range strings.Split(signedQuery, "&") {
		if strings.HasPrefix(pair, "uifid=") {
			if v, err := url.QueryUnescape(pair[len("uifid="):]); err == nil {
				uifidValue = v
			} else {
				uifidValue = pair[len("uifid="):]
			}
			break
		}
	}
	if uifidValue == "" {
		uifidValue = uifid
	}

	plain := uifidValue + "_" + strconv.FormatInt(ts, 10) + "_" + websignConst + "_" + signedQuery
	sum := md5.Sum([]byte(plain))
	return ts, hex.EncodeToString(sum[:]), signedQuery
}

// SignURL returns the URL that must be sent, with canonical query, timestamp
// and signature appended.
func SignURL(rawURL string, ts int64, uifid string) string {
	base, _ := splitTimestampSignature(rawURL)
	ts, sig, signedQuery := SecSDKSign(rawURL, ts, uifid)
	return base + "?" + signedQuery + "&x-secsdk-web-signature=" + sig
}

func IsProtected(path string) bool {
	return ProtectedPaths[path]
}

func canonicalQuery(query string) string {
	parts := make([]string, 0)
	for _, pair := range strings.Split(query, "&") {
		if pair == "" {
			continue
		}
		key, value, _ := strings.Cut(pair, "=")
		key = unquotePlus(key)
		value = unquotePlus(value)
		parts = append(parts, key+"="+encodeComponent(value))
	}
	return strings.Join(parts, "&")
}

func unquotePlus(s string) string {
	v, err := url.QueryUnescape(s)
	if err != nil {
		return s
	}
	return v
}

// encodeComponent is the Go equivalent of JavaScript encodeURIComponent with
// the extra safe characters used by the secsdk canonicalizer.
func encodeComponent(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if isUnreserved(ch) || ch == '!' || ch == '*' || ch == '\'' || ch == '(' || ch == ')' {
			b.WriteByte(ch)
			continue
		}
		b.WriteByte('%')
		b.WriteByte(upperHex[ch>>4])
		b.WriteByte(upperHex[ch&0x0f])
	}
	return b.String()
}

func isUnreserved(ch byte) bool {
	return (ch >= 'A' && ch <= 'Z') || (ch >= 'a' && ch <= 'z') ||
		(ch >= '0' && ch <= '9') || ch == '-' || ch == '_' || ch == '.' || ch == '~'
}

const upperHex = "0123456789ABCDEF"

func splitTimestampSignature(rawURL string) (string, string) {
	base, query, found := strings.Cut(rawURL, "?")
	if !found {
		return base, ""
	}
	kept := make([]string, 0)
	for _, pair := range strings.Split(query, "&") {
		if pair == "" {
			continue
		}
		name, _, _ := strings.Cut(pair, "=")
		if name == "timestamp" || name == "x-secsdk-web-signature" {
			continue
		}
		kept = append(kept, pair)
	}
	return base, strings.Join(kept, "&")
}

func containsString(values []string, target string) bool {
	for _, v := range values {
		if v == target {
			return true
		}
	}
	return false
}

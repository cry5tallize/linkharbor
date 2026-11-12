package douyin

import (
	"crypto/rand"
	"encoding/hex"
	"strconv"
	"strings"
	"time"
)

// browserCookieOrder mirrors the wire order observed in the Python project's
// Chrome captures.  Unlisted cookies keep their original relative order after
// the known ones.
var browserCookieOrder = []string{
	"bd_ticket_guard_client_web_domain", "n_mh", "has_biz_token",
	"__security_server_data_status", "_bd_ticket_crypt_doamin",
	"SEARCH_RESULT_LIST_TYPE", "live_use_vvc", "store-region",
	"store-region-src", "d_ticket", "is_staff_user", "enter_pc_once",
	"hevc_supported", "passport_csrf_token", "passport_csrf_token_default",
	"UIFID", "uid_tt", "uid_tt_ss", "sid_tt", "sessionid", "sessionid_ss",
	"bd_ticket_guard_ts_sign_id", "__security_mc_1_s_sdk_crypt_sdk",
	"__security_mc_1_s_sdk_cert_key",
	"__security_mc_1_s_sdk_sign_data_key_web_protect", "is_dbsc",
	"is_support_rtm_web_ts", "stream_recommend_feed_params",
	"home_can_add_dy_2_desktop", "strategyABtestKey",
	"publish_badge_show_info", "is_dash_user", "sid_guard",
	"session_tlb_tag", "sid_ucp_v1", "ssid_ucp_v1", "IsDouyinActive",
	"x-web-secsdk-uid", "ttwid", "csrf_session_id", "s_v_web_id",
	"odin_tt", "x_tt_token", "fpk1", "fpk2",
}

type cookiePair struct {
	name  string
	value string
}

// Cookies is an ordered cookie jar.  Order matters because Chromium sends the
// Cookie header in insertion order, and the upstream service can compare it.
type Cookies struct {
	pairs     []cookiePair
	index     map[string]int
	rawTokens []string
}

// ParseCookies parses a browser Cookie header, preserving order and bare
// tokens (for example a lone "douyin.com" segment).
func ParseCookies(raw string) *Cookies {
	c := &Cookies{index: make(map[string]int)}
	for _, item := range strings.Split(raw, ";") {
		item = strings.TrimSpace(item)
		if item == "" {
			continue
		}
		name, value, ok := strings.Cut(item, "=")
		if !ok {
			c.rawTokens = append(c.rawTokens, name)
			continue
		}
		c.Set(name, value)
	}
	c.normalize()
	return c
}

// NewCookies creates an empty ordered cookie jar.
func NewCookies() *Cookies {
	return &Cookies{index: make(map[string]int)}
}

// Set inserts or updates a cookie.  Updating keeps the original position,
// matching Python dict semantics.
func (c *Cookies) Set(name, value string) {
	if c.index == nil {
		c.index = make(map[string]int)
	}
	if i, ok := c.index[name]; ok {
		c.pairs[i].value = value
		return
	}
	c.index[name] = len(c.pairs)
	c.pairs = append(c.pairs, cookiePair{name: name, value: value})
}

// Get returns the cookie value, or "" when absent.
func (c *Cookies) Get(name string) string {
	if c == nil || c.index == nil {
		return ""
	}
	if i, ok := c.index[name]; ok {
		return c.pairs[i].value
	}
	return ""
}

// Delete removes a cookie.
func (c *Cookies) Delete(name string) {
	if c == nil || c.index == nil {
		return
	}
	i, ok := c.index[name]
	if !ok {
		return
	}
	c.pairs = append(c.pairs[:i], c.pairs[i+1:]...)
	delete(c.index, name)
	for j := i; j < len(c.pairs); j++ {
		c.index[c.pairs[j].name] = j
	}
}

// Clone returns a deep copy.
func (c *Cookies) Clone() *Cookies {
	out := &Cookies{
		pairs:     append([]cookiePair(nil), c.pairs...),
		index:     make(map[string]int, len(c.index)),
		rawTokens: append([]string(nil), c.rawTokens...),
	}
	for k, v := range c.index {
		out.index[k] = v
	}
	return out
}

// String serializes the cookie header in browser wire order.
func (c *Cookies) String() string {
	if c == nil {
		return ""
	}
	parts := make([]string, 0, len(c.pairs)+len(c.rawTokens))
	for _, p := range c.pairs {
		if c.isRawToken(p.name) {
			parts = append(parts, p.name)
			continue
		}
		parts = append(parts, p.name+"="+p.value)
	}
	for _, token := range c.rawTokens {
		if _, ok := c.index[token]; !ok {
			parts = append(parts, token)
		}
	}
	return strings.Join(parts, "; ")
}

func (c *Cookies) isRawToken(name string) bool {
	for _, token := range c.rawTokens {
		if token == name {
			return true
		}
	}
	return false
}

// Names returns the cookie names in current order.
func (c *Cookies) Names() []string {
	out := make([]string, len(c.pairs))
	for i, p := range c.pairs {
		out[i] = p.name
	}
	return out
}

func (c *Cookies) normalize() {
	rank := make(map[string]int, len(browserCookieOrder))
	for i, name := range browserCookieOrder {
		rank[name] = i
	}
	known := make([]cookiePair, 0, len(c.pairs))
	rest := make([]cookiePair, 0, len(c.pairs))
	for _, p := range c.pairs {
		if _, ok := rank[p.name]; ok {
			known = append(known, p)
		} else {
			rest = append(rest, p)
		}
	}
	sortPairsByRank(known, rank)
	c.pairs = append(known, rest...)
	c.reindex()
}

func sortPairsByRank(pairs []cookiePair, rank map[string]int) {
	// Insertion sort keeps this dependency-free and is fine for a cookie jar.
	for i := 1; i < len(pairs); i++ {
		cur := pairs[i]
		j := i - 1
		for j >= 0 && rank[pairs[j].name] > rank[cur.name] {
			pairs[j+1] = pairs[j]
			j--
		}
		pairs[j+1] = cur
	}
}

func (c *Cookies) reindex() {
	c.index = make(map[string]int, len(c.pairs))
	for i, p := range c.pairs {
		c.index[p.name] = i
	}
}

// prepare adds the presence-only cookies the browser writes, drops the
// query-only msToken and ensures verifyFp/fp has a value.
func (c *Cookies) prepare() {
	c.Delete("msToken")
	if c.Get("s_v_web_id") == "" {
		c.Set("s_v_web_id", generateSVWebID())
	}
	setIfEmpty(c, "__security_server_data_status", "1")
	setIfEmpty(c, "__security_mc_1_s_sdk_cert_key", randomHex(9))
	setIfEmpty(c, "__security_mc_1_s_sdk_sign_data_key_web_protect", randomHex(9))
	setIfEmpty(c, "_bd_ticket_crypt_doamin", "2")
	setIfEmpty(c, "csrf_session_id", randomHex(16))
	setIfEmpty(c, "SEARCH_RESULT_LIST_TYPE", `"single"`)
	setIfEmpty(c, "live_use_vvc", `"false"`)
	setIfEmpty(c, "publish_badge_show_info", "0,0,0,0")
	c.normalize()
}

func setIfEmpty(c *Cookies, name, value string) {
	if c.Get(name) == "" {
		c.Set(name, value)
	}
}

const svCharset = "0123456789ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz"

// generateSVWebID reproduces verify_<base36-ms>_<8>_<4>_4xxx_<89ab>xxx_<12>.
func generateSVWebID() string {
	base36 := strconv.FormatInt(time.Now().UnixMilli(), 36)
	return "verify_" + base36 + "_" +
		randomChars(8) + "_" + randomChars(4) + "_4" + randomChars(3) + "_" +
		string("89ab"[randomByte()%4]) + randomChars(3) + "_" + randomChars(12)
}

func randomChars(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		for i := range buf {
			buf[i] = byte(time.Now().UnixNano() >> (i % 8))
		}
	}
	for i := range buf {
		buf[i] = svCharset[int(buf[i])%len(svCharset)]
	}
	return string(buf)
}

func randomByte() int {
	var b [1]byte
	if _, err := rand.Read(b[:]); err != nil {
		return int(time.Now().UnixNano() & 0xff)
	}
	return int(b[0])
}

func randomHex(n int) string {
	buf := make([]byte, n)
	if _, err := rand.Read(buf); err != nil {
		return strings.Repeat("0", n*2)
	}
	return hex.EncodeToString(buf)
}

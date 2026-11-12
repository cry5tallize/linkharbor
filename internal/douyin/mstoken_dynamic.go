package douyin

import (
	"context"
	cryptorand "crypto/rand"
	_ "embed"
	"fmt"
	"math"
	mrand "math/rand/v2"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Keep profiles/mstoken_profile.json in sync with utils/mstoken_profile.json
// from the Python implementation.
//
//go:embed profiles/mstoken_profile.json
var mstokenProfileJSON []byte

const (
	mstokenAlphabet = "Dkdpgh4ZKsQB80/Mfvw36XI1R25+WUAlEi7NLboqYTOPuzmFjJnryx9HVGcaStCe"
	mstokenTokenURL = "https://mssdk.bytedance.com/web/r/token?ms_appid=6383"
)

var (
	mstokenProfileOnce sync.Once
	mstokenProfileTmpl *jsonNode
	mstokenProfileErr  error
)

func loadMSTokenProfile() (*jsonNode, error) {
	mstokenProfileOnce.Do(func() {
		mstokenProfileTmpl, mstokenProfileErr = decodeOrderedJSON(mstokenProfileJSON)
	})
	return mstokenProfileTmpl, mstokenProfileErr
}

// MSTokenBuildOptions controls the deterministic parts of the mssdk strData
// report.  Zero values select the same defaults as the Python implementation:
// aid=6383, page_id=6241, a random UUID, a random collectTime and the current
// timestamp.
type MSTokenBuildOptions struct {
	AID             int
	PageID          int
	UUID            string
	CollectTimeRaw  string // raw JSON number, e.g. "123.4567890123"
	Nonce           *int
	TimestampMillis *int64
}

func (o MSTokenBuildOptions) normalized() MSTokenBuildOptions {
	if o.AID == 0 {
		o.AID = 6383
	}
	if o.PageID == 0 {
		o.PageID = 6241
	}
	if o.UUID == "" {
		o.UUID = uuid4()
	}
	if o.CollectTimeRaw == "" {
		o.CollectTimeRaw = randomCollectTime()
	}
	return o
}

// BuildMSTokenPlaintext builds the exact JSON plaintext that is RC4-encrypted
// into mssdk's strData field.
func BuildMSTokenPlaintext(opts MSTokenBuildOptions, fp Fingerprint) (string, error) {
	fp = mergeFingerprint(DefaultFingerprint(), fp)
	opts = opts.normalized()

	tmpl, err := loadMSTokenProfile()
	if err != nil {
		return "", err
	}
	data := tmpl.clone()
	nWID := data.get("nWID")
	if nWID == nil || nWID.kind != jsonObject {
		return "", fmt.Errorf("douyin: mstoken profile has no nWID object")
	}

	screen := nWID.ensureObject("screen")
	screen.setInt("height", int64(atoiDefault(fp.ScreenHeight, 1440)))
	screen.setInt("width", int64(atoiDefault(fp.ScreenWidth, 2560)))
	screen.setInt("availHeight", int64(fp.Geo[5]))
	screen.setInt("availWidth", int64(fp.Geo[4]))
	screen.setInt("availTop", 0)
	screen.setInt("availLeft", 0)

	navigator := nWID.ensureObject("navigator")
	navigator.setInt("hardwareConcurrency", int64(atoiDefault(fp.CPUCoreNum, 20)))
	navigator.setString("userAgent", fp.UA)

	webgl := nWID.ensureObject("webgl")
	webgl.setString("renderer", fp.WebGLRenderer)
	webgl.setString("vendor", fp.WebGLVendor)

	audio := nWID.ensureObject("audio")
	audioContext := audio.ensureObject("audioContext")
	audioContext.setString("state", "running")

	msVersion := "0.0.0.1"
	if node := nWID.get("ms_version"); node != nil && node.kind == jsonString {
		msVersion = node.s
	}
	nWID.delete("ms_version")

	custom := &jsonNode{kind: jsonObject}
	custom.setString("version", msVersion)
	custom.setString("fxgDid", "")
	custom.setString("uuid", opts.UUID)
	custom.setRawNumber("collectTime", opts.CollectTimeRaw)
	custom.setInt("aid", int64(opts.AID))
	custom.setInt("pageId", int64(opts.PageID))
	nWID.setString("custom", string(custom.marshal()))
	nWID.setString("ms_version", msVersion)

	wID := data.get("wID")
	if wID == nil {
		return "", fmt.Errorf("douyin: mstoken profile has no wID object")
	}
	root := &jsonNode{kind: jsonObject}
	root.set("nWID", nWID)
	root.set("wID", wID)
	return string(root.marshal()), nil
}

// BuildMSTokenReport builds the full mssdk /web/r/token request body.
func BuildMSTokenReport(opts MSTokenBuildOptions, fp Fingerprint) (string, error) {
	opts = opts.normalized()
	plaintext, err := BuildMSTokenPlaintext(opts, fp)
	if err != nil {
		return "", err
	}

	nonce := randomNonce()
	if opts.Nonce != nil {
		nonce = *opts.Nonce & 0xff
	}
	timestamp := time.Now().UnixMilli()
	if opts.TimestampMillis != nil {
		timestamp = *opts.TimestampMillis
	}

	strData := encodeStrData([]byte(plaintext), nonce)
	envelope := &jsonNode{kind: jsonObject}
	envelope.setInt("magic", 538969122)
	envelope.setInt("version", 1)
	envelope.setInt("dataType", 8)
	envelope.setString("strData", strData)
	envelope.setInt("tspFromClient", timestamp)
	envelope.setInt("ulr", 0)
	return string(envelope.marshal()), nil
}

func encodeStrData(plaintext []byte, nonce int) string {
	cipher := rc4Standard([]byte{byte(nonce)}, plaintext)
	raw := make([]byte, 0, len(cipher)+2)
	raw = append(raw, 0x41, byte(nonce))
	raw = append(raw, cipher...)
	values := make([]int, len(raw))
	for i, b := range raw {
		values[i] = int(b)
	}
	return b64Custom(values, mstokenAlphabet)
}

// rc4Standard is the plain RC4 used by mssdk (a_bogus uses a variant).
func rc4Standard(key, data []byte) []byte {
	var s [256]int
	for i := 0; i < 256; i++ {
		s[i] = i
	}
	j := 0
	for i := 0; i < 256; i++ {
		j = (j + s[i] + int(key[i%len(key)])) & 255
		s[i], s[j] = s[j], s[i]
	}
	out := make([]byte, len(data))
	i, j := 0, 0
	for n, b := range data {
		i = (i + 1) & 255
		j = (j + s[i]) & 255
		s[i], s[j] = s[j], s[i]
		out[n] = b ^ byte(s[(s[i]+s[j])&255])
	}
	return out
}

// BuildMSSDKHeaders mirrors utils/mstoken.py::_mssdk_headers.
func BuildMSSDKHeaders(fp Fingerprint) *Headers {
	h := NewHeaders()
	h.Set("sec-ch-ua-platform", fp.SecCHUAPlatform)
	h.Set("referer", "https://www.douyin.com/")
	h.Set("user-agent", fp.UA)
	h.Set("sec-ch-ua", fp.SecCHUA)
	h.Set("content-type", "text/plain;charset=UTF-8")
	h.Set("sec-ch-ua-mobile", "?0")
	h.Set("accept", "*/*")
	h.Set("accept-language", "zh-CN,zh;q=0.9")
	h.Set("cache-control", "no-cache")
	h.Set("origin", "https://www.douyin.com")
	h.Set("pragma", "no-cache")
	h.Set("priority", "u=1, i")
	h.Set("sec-fetch-dest", "empty")
	h.Set("sec-fetch-mode", "cors")
	h.Set("sec-fetch-site", "cross-site")
	return h
}

func (c *Client) exchangeMSToken(ctx context.Context) (string, error) {
	body, err := BuildMSTokenReport(MSTokenBuildOptions{}, c.fp)
	if err != nil {
		return "", err
	}
	target := c.cfg.MSTokenURL
	if target == "" {
		target = mstokenTokenURL
	}
	if old := c.msCache.peek(); old != "" {
		target += "&msToken=" + url.QueryEscape(old)
	}
	resp, err := c.doHTTPPostNoCookie(ctx, target, BuildMSSDKHeaders(c.fp), []byte(body))
	if err != nil {
		return "", err
	}
	if token := resp.HeaderGet("X-Ms-Token"); token != "" {
		return token, nil
	}
	for _, value := range resp.HeaderValues("Set-Cookie") {
		if token := extractMSTokenFromSetCookie(value); token != "" {
			return token, nil
		}
	}
	return "", fmt.Errorf("douyin: mssdk response missing x-ms-token")
}

var msTokenCookieRe = regexp.MustCompile(`(?i)(?:^|[;,])\s*msToken=([^;,\s]+)`)

func extractMSTokenFromSetCookie(value string) string {
	if m := msTokenCookieRe.FindStringSubmatch(value); len(m) == 2 {
		return m[1]
	}
	return ""
}

func randomCollectTime() string {
	v := 40 + 120*mrand.Float64()
	v = math.Round(v*1e10) / 1e10
	s := strconv.FormatFloat(v, 'g', -1, 64)
	if !strings.ContainsAny(s, ".eE") {
		s += ".0" // Python json.dumps renders an integral float as "40.0"
	}
	return s
}

func randomNonce() int {
	var b [1]byte
	if _, err := cryptorand.Read(b[:]); err != nil {
		return int(time.Now().UnixNano() & 0xff)
	}
	return int(b[0])
}

func uuid4() string {
	var b [16]byte
	if _, err := cryptorand.Read(b[:]); err != nil {
		for i := range b {
			b[i] = byte(time.Now().UnixNano() >> (i % 8))
		}
	}
	b[6] = (b[6] & 0x0f) | 0x40
	b[8] = (b[8] & 0x3f) | 0x80
	return fmt.Sprintf("%08x-%04x-%04x-%04x-%012x",
		b[0:4], b[4:6], b[6:8], b[8:10], b[10:16])
}

package douyin

import (
	"bytes"
	"context"
	cryptorand "crypto/rand"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
	"sync"
	"time"

	http "github.com/bogdanfinn/fhttp"
	tls_client "github.com/bogdanfinn/tls-client"
	"github.com/bogdanfinn/tls-client/profiles"
)

const (
	defaultBaseURL = "https://www.douyin.com"
	defaultTimeout = 30 * time.Second
	msTokenTTL     = 10 * time.Minute
)

// Config configures a Client.  Only Cookie is required.
type Config struct {
	// Cookie is the full browser Cookie header captured from douyin.com.
	Cookie string
	// Proxy is an optional proxy URL, e.g. "http://127.0.0.1:7890".
	Proxy string
	// Timeout defaults to 30s.
	Timeout time.Duration
	// Logger defaults to slog.Default().
	Logger Logger
	// Profile overrides the TLS fingerprint profile (default Chrome_154).
	Profile *profiles.ClientProfile
	// Fingerprint overrides the device/browser values.  Nil uses the captured
	// Chrome profile (also overridable through DY_FP_* environment variables).
	Fingerprint *Fingerprint
	// HTTPClient lets callers inject a pre-built tls-client (for tests or for
	// sharing one transport across multiple SDK instances).
	HTTPClient tls_client.HttpClient
	// MSTokenProvider overrides the built-in mssdk msToken exchange.  Nil uses
	// the mssdk /web/r/token chain and falls back to a random token on error.
	MSTokenProvider MSTokenProvider
	// DisableDynamicMSToken forces the random 107-character token.  It is
	// mainly useful for offline tests and for callers that inject their own
	// MSTokenProvider.
	DisableDynamicMSToken bool
	// MSTokenURL overrides the mssdk endpoint.  Nil/empty uses
	// https://mssdk.bytedance.com/web/r/token?ms_appid=6383.
	MSTokenURL string
	// OwnSecUID lets GetUserWorks send from_user_page=0 for your own profile.
	// It is optional; without it the SDK treats every profile as "other user".
	OwnSecUID string
	// MaxPages bounds GetUserAllWorks pagination.  0 means no limit; callers
	// should normally rely on context cancellation instead.
	MaxPages int
}

// Client is a read-only Douyin web API client.  It is safe for concurrent use.
type Client struct {
	cfg     Config
	logger  Logger
	fp      Fingerprint
	http    tls_client.HttpClient
	abogus  *ABogusSigner
	msCache tokenCache

	cookieMu sync.RWMutex
	cookies  *Cookies

	mu             sync.Mutex
	webid          string
	webidResolving bool
	ownSecUID      string
}

// New creates a Client from a browser Cookie.
func New(cfg Config) (*Client, error) {
	if strings.TrimSpace(cfg.Cookie) == "" {
		return nil, ErrEmptyCookie
	}

	logger := cfg.Logger
	if logger == nil {
		logger = NewDefaultLogger()
	}
	fp := DefaultFingerprint()
	if cfg.Fingerprint != nil {
		fp = mergeFingerprint(fp, *cfg.Fingerprint)
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = defaultTimeout
	}

	cookies := ParseCookies(cfg.Cookie)
	cookies.prepare()

	httpClient := cfg.HTTPClient
	if httpClient == nil {
		profile := profiles.Chrome_154
		if cfg.Profile != nil {
			profile = *cfg.Profile
		}
		// Deliberately no cookie jar: the SDK owns the Cookie header so that
		// SetCookies/SetCookie take effect immediately.  A jar would make
		// fhttp append stale cookies on top of the explicit header.
		opts := []tls_client.HttpClientOption{
			tls_client.WithClientProfile(profile),
			tls_client.WithTimeoutMilliseconds(int(timeout.Milliseconds())),
			tls_client.WithNotFollowRedirects(),
			tls_client.WithRandomTLSExtensionOrder(),
		}
		if cfg.Proxy != "" {
			opts = append(opts, tls_client.WithProxyUrl(cfg.Proxy))
		}
		hc, err := tls_client.NewHttpClient(logger, opts...)
		if err != nil {
			return nil, fmt.Errorf("douyin: create http client: %w", err)
		}
		httpClient = hc
	}

	return &Client{
		cfg:       cfg,
		logger:    logger,
		fp:        fp,
		http:      httpClient,
		abogus:    NewABogusSigner(WithABogusUA(fp.UA), WithABogusGeo(fp.Geo)),
		cookies:   cookies,
		ownSecUID: cfg.OwnSecUID,
	}, nil
}

// Close releases idle connections held by the transport.
func (c *Client) Close() {
	if c.http != nil {
		c.http.Close()
	}
}

// Fingerprint returns the active device profile.
func (c *Client) Fingerprint() Fingerprint { return c.fp }

// HTTPClient exposes the underlying transport for advanced use.
func (c *Client) HTTPClient() tls_client.HttpClient { return c.http }

// Cookies returns a copy of the current cookie jar.
func (c *Client) Cookies() *Cookies {
	c.cookieMu.RLock()
	defer c.cookieMu.RUnlock()
	return c.cookies.Clone()
}

// SetCookie inserts or updates one cookie and re-normalizes the wire order.
// Changing ttwid/sessionid/UIFID also drops the msToken cache because the
// token is bound to that session/device.
func (c *Client) SetCookie(name, value string) {
	c.cookieMu.Lock()
	c.cookies.Set(name, value)
	c.cookies.normalize()
	c.cookieMu.Unlock()

	switch name {
	case "ttwid", "sessionid", "UIFID":
		c.msCache.reset()
	}
}

// CookieString returns the current Cookie header.  It is useful for
// diagnostics; avoid logging it in production.
func (c *Client) CookieString() string {
	return c.cookieHeader()
}

// SetCookies replaces the whole cookie jar from a browser Cookie header.
func (c *Client) SetCookies(raw string) {
	next := ParseCookies(raw)
	next.prepare()
	c.cookieMu.Lock()
	c.cookies = next
	c.cookieMu.Unlock()

	// A different cookie can belong to a different device/ttwid, so cached
	// device-bound material must not leak across accounts.
	c.msCache.reset()
	c.mu.Lock()
	c.webid = ""
	c.mu.Unlock()
}

// SetOwnSecUID configures the current account's sec_uid so GetUserWorks can
// send from_user_page=0 for your own profile.
func (c *Client) SetOwnSecUID(secUID string) {
	c.mu.Lock()
	c.ownSecUID = secUID
	c.mu.Unlock()
}

// SetMSToken pins an msToken manually.
func (c *Client) SetMSToken(token string) {
	c.msCache.set(token)
}

// RawGet is an escape hatch for endpoints not wrapped by this SDK.  Cookie
// handling, risk-control detection and logging are still applied.
func (c *Client) RawGet(ctx context.Context, rawURL string, headers *Headers) (Response, error) {
	if headers == nil {
		headers = BuildGETHeaders(c.fp, "", c.uifid())
	}
	return c.doGet(ctx, rawURL, headers)
}

func (c *Client) doGet(ctx context.Context, rawURL string, headers *Headers) (Response, error) {
	resp, err := c.doHTTPGet(ctx, rawURL, headers)
	if err != nil {
		return resp, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return resp, &StatusError{StatusCode: resp.StatusCode}
	}
	if risk := checkRisk(resp); risk != nil {
		return resp, risk
	}
	return resp, nil
}

// doHTTPGet performs a request without interpreting the response body.  It
// exists for HTML endpoints that are not expected to return JSON.
func (c *Client) doHTTPGet(ctx context.Context, rawURL string, headers *Headers) (Response, error) {
	return c.doHTTP(ctx, http.MethodGet, rawURL, headers, nil, true, true)
}

// doHTTPPostNoCookie is used for the cross-site mssdk exchange: Douyin's
// .douyin.com cookies do not belong on mssdk.bytedance.com, and the response's
// msToken cookie must not leak into subsequent www requests.
func (c *Client) doHTTPPostNoCookie(ctx context.Context, rawURL string, headers *Headers, body []byte) (Response, error) {
	return c.doHTTP(ctx, http.MethodPost, rawURL, headers, body, false, false)
}

func (c *Client) doHTTP(ctx context.Context, method, rawURL string, headers *Headers, body []byte, withCookie, mergeCookies bool) (Response, error) {
	var reader io.Reader
	if body != nil {
		reader = bytes.NewReader(body)
	}
	req, err := http.NewRequestWithContext(ctx, method, rawURL, reader)
	if err != nil {
		return Response{}, err
	}
	order := make([]string, 0, len(headers.Pairs())+1)
	for _, p := range headers.Pairs() {
		req.Header.Set(p.name, p.value)
		order = append(order, p.name)
	}
	if withCookie {
		if cookie := c.cookieHeader(); cookie != "" {
			req.Header.Set("cookie", cookie)
			order = append(order, "cookie")
		}
	}
	req.Header[http.HeaderOrderKey] = order
	req.Header[http.PHeaderOrderKey] = []string{":method", ":authority", ":scheme", ":path"}

	c.logger.Debug("%s %s", method, stripQuery(rawURL))
	rawResp, err := c.http.Do(req)
	if err != nil {
		c.logger.Error("%s %s failed: %v", method, stripQuery(rawURL), err)
		return Response{}, err
	}
	defer rawResp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(rawResp.Body, (16<<20)+1))
	if err != nil {
		return Response{}, err
	}
	if len(raw) > 16<<20 {
		return Response{}, ErrMetadataLimit
	}
	if mergeCookies {
		c.mergeSetCookies(rawResp)
	}

	out := Response{
		StatusCode: rawResp.StatusCode,
		Header:     map[string][]string(rawResp.Header),
		Raw:        raw,
	}
	c.logger.Debug("%s %s -> %d (%d bytes)", method, stripQuery(rawURL), rawResp.StatusCode, len(raw))
	return out, nil
}

func (c *Client) mergeSetCookies(resp *http.Response) {
	fresh := resp.Cookies()
	if len(fresh) == 0 {
		return
	}
	c.cookieMu.Lock()
	defer c.cookieMu.Unlock()
	for _, ck := range fresh {
		c.cookies.Set(ck.Name, ck.Value)
	}
}

func (c *Client) cookieHeader() string {
	c.cookieMu.RLock()
	defer c.cookieMu.RUnlock()
	return c.cookies.String()
}

func (c *Client) uifid() string {
	c.cookieMu.RLock()
	defer c.cookieMu.RUnlock()
	return c.cookies.Get("UIFID")
}

func (c *Client) svWebID() string {
	c.cookieMu.RLock()
	v := c.cookies.Get("s_v_web_id")
	c.cookieMu.RUnlock()
	if v != "" {
		return v
	}
	v = generateSVWebID()
	c.SetCookie("s_v_web_id", v)
	return v
}

func (c *Client) msToken(ctx context.Context) string {
	if v := c.msCache.get(msTokenTTL); v != "" {
		return v
	}

	var (
		tok string
		err error
	)
	switch {
	case c.cfg.MSTokenProvider != nil:
		tok, err = c.cfg.MSTokenProvider.Token(ctx)
	case !c.cfg.DisableDynamicMSToken:
		tok, err = c.exchangeMSToken(ctx)
	}
	if err != nil || tok == "" {
		if err != nil {
			c.logger.Warn("msToken exchange failed, using random token: %v", err)
		}
		tok = RandomMSToken()
	}
	c.msCache.set(tok)
	return tok
}

// WebID resolves and caches the device webid used by most www endpoints.
func (c *Client) WebID(ctx context.Context) (string, error) {
	return c.webID(ctx)
}

func (c *Client) webID(ctx context.Context) (string, error) {
	c.mu.Lock()
	if c.webid != "" {
		v := c.webid
		c.mu.Unlock()
		return v, nil
	}
	if c.webidResolving {
		c.mu.Unlock()
		return generateFakeWebID(19), nil
	}
	c.webidResolving = true
	c.mu.Unlock()

	defer func() {
		c.mu.Lock()
		c.webidResolving = false
		c.mu.Unlock()
	}()

	fake := generateFakeWebID(19)
	id, err := c.getDeviceID(ctx, fake)
	if err != nil || id == "" {
		if err != nil {
			c.logger.Debug("webid exchange failed: %v", err)
		}
		id = c.webIDFromPage(ctx)
	}
	if id == "" {
		id = fake
	}
	c.mu.Lock()
	c.webid = id
	c.mu.Unlock()
	return id, nil
}

func (c *Client) getDeviceID(ctx context.Context, webid string) (string, error) {
	params := NewParams(c.fp)
	params.WithPlatform("", "", "")
	params.Set("publish_video_strategy_type", "2")
	params.WithWebID(webid)
	params.WithMSToken(RandomMSToken())
	fp := c.svWebID()
	params.Set("verifyFp", fp)
	params.Set("fp", fp)
	params.WithABogus(c.abogus, "www.douyin.com")

	headers := BuildGETHeaders(c.fp, "https://www.douyin.com/discover", c.uifid())
	resp, err := c.doGet(ctx, defaultBaseURL+"/aweme/v1/web/query/user?"+params.EncodedString(), headers)
	if err != nil {
		return "", err
	}
	var data struct {
		ID json.RawMessage `json:"id"`
	}
	if err := resp.JSON(&data); err != nil {
		return "", err
	}
	return trimJSONString(data.ID), nil
}

func (c *Client) webIDFromPage(ctx context.Context) string {
	headers := BuildGETHeaders(c.fp, "https://www.douyin.com/", "")
	resp, err := c.doGet(ctx, "https://www.douyin.com/discover?modal_id=7376449060384935209", headers)
	if err != nil {
		return ""
	}
	m := userUniqueIDRe.FindSubmatch(resp.Raw)
	if len(m) < 2 {
		return ""
	}
	return string(m[1])
}

var userUniqueIDRe = regexp.MustCompile(`\\"user_unique_id\\":\\"(.*?)\\"`)

func generateFakeWebID(n int) string {
	buf := make([]byte, n)
	if _, err := randRead(buf); err != nil {
		for i := range buf {
			buf[i] = byte(time.Now().UnixNano() >> (i % 8))
		}
	}
	for i := range buf {
		buf[i] = '0' + (buf[i] % 10)
	}
	return string(buf)
}

// randRead is a variable so tests can stub randomness if needed.
var randRead = cryptorand.Read

func trimJSONString(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	s = strings.Trim(s, `"`)
	return s
}

func stripQuery(rawURL string) string {
	base, _, _ := strings.Cut(rawURL, "?")
	return base
}

func checkRisk(r Response) error {
	text := strings.TrimLeft(string(r.Raw), " \t\r\n")

	if bd := r.HeaderGet("X-Vc-Bdturing-Parameters"); bd != "" {
		subtype := ""
		if raw, err := base64.StdEncoding.DecodeString(bd + strings.Repeat("=", (4-len(bd)%4)%4)); err == nil {
			var info map[string]any
			if json.Unmarshal(raw, &info) == nil {
				if v, ok := info["subtype"].(string); ok {
					subtype = v
				}
			}
		}
		if subtype == "" {
			subtype = "未知类型"
		}
		return &RiskError{
			Kind:       "bdturing",
			Message:    "触发人机验证（bdturing " + subtype + "）",
			LogID:      r.LogID(),
			StatusCode: r.StatusCode,
			Body:       r.Raw,
		}
	}

	if pp := r.HeaderGet("X-Tt-Verify-Passport-Decision"); pp != "" {
		scene := ""
		var info struct {
			EventParams struct {
				VerifyScene string `json:"verify_scene"`
			} `json:"event_params"`
		}
		if json.Unmarshal([]byte(pp), &info) == nil {
			scene = info.EventParams.VerifyScene
		}
		if scene == "" {
			scene = "未知"
		}
		return &RiskError{
			Kind:       "passport_verify",
			Message:    "需要二次身份验证（scene=" + scene + "）",
			LogID:      r.LogID(),
			StatusCode: r.StatusCode,
			Body:       r.Raw,
		}
	}

	if strings.HasPrefix(text, "{") || strings.HasPrefix(text, "[") {
		return nil
	}
	if text == "" {
		return &RiskError{
			Kind:       "empty",
			Message:    fmt.Sprintf("接口返回空响应（HTTP %d），通常是签名参数不对或被风控拦截", r.StatusCode),
			LogID:      r.LogID(),
			StatusCode: r.StatusCode,
			Body:       r.Raw,
		}
	}

	if strings.Contains(text, "__ac_nonce") || strings.Contains(text, "_$jsvmprt") {
		return &RiskError{
			Kind:       "challenge",
			Message:    "命中 acrawler 挑战页，需要 __ac_signature",
			LogID:      r.LogID(),
			StatusCode: r.StatusCode,
			Body:       r.Raw,
		}
	}

	preview := text
	if len(preview) > 120 {
		preview = preview[:120]
	}
	return &RiskError{
		Kind:       "non_json",
		Message:    fmt.Sprintf("接口返回非 JSON（HTTP %d）：%q", r.StatusCode, preview),
		LogID:      r.LogID(),
		StatusCode: r.StatusCode,
		Body:       r.Raw,
	}
}

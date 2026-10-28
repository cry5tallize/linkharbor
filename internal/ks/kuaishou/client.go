package kuaishou

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/cry5tallize/xhs_spider_desktop/internal/ks/sign"
)

const (
	// origin is the live site. It keeps its name so existing call sites and
	// tests stay readable.
	origin = "https://live.kuaishou.com"
	// wwwOrigin serves the works REST endpoints and the GraphQL API.
	wwwOrigin = "https://www.kuaishou.com"
)

// Config configures a Client.
type Config struct {
	// Cookie is a single-line Cookie header. It is ignored when CookieSource is
	// set. An empty value means anonymous.
	Cookie string

	// CookieSource supplies the Cookie header per request. Implement it when
	// the credential can be refreshed, for example by an embedded browser that
	// keeps the page SDK running. It takes precedence over Cookie.
	CookieSource CookieSource

	// ProxyAddr is an explicit HTTP or HTTPS proxy. An empty value still allows
	// the standard library's environment proxy.
	ProxyAddr string

	// Transport overrides the HTTP transport. The default mimics Chrome's TLS
	// handshake (see ChromeTransport); pass StdTransport to use the standard
	// library handshake instead, for example when a proxy terminates TLS.
	Transport http.RoundTripper

	// Timeout bounds each request. Zero means 20 seconds.
	Timeout time.Duration

	// SkipUserInfo skips the cookie-based live-status precheck in FetchLive.
	// It halves the request count on live rooms but loses the "offline, so no
	// page request needed" shortcut.
	SkipUserInfo bool

	// Profile overrides the browser identity. The zero value is ChromeProfile.
	Profile Profile

	// RequestsPerSecond caps the request rate. Zero means unlimited, which is
	// the fastest way to be challenged. Start at 1 or lower.
	RequestsPerSecond float64

	// Burst is the token bucket depth. Zero means 1.
	Burst int

	// MaxRetries is how many times a retryable failure is retried. Zero means
	// no retries. Risk-control and rate-limit answers are never retried.
	MaxRetries int

	// RetryBaseDelay is the first backoff step. Zero means 500 milliseconds.
	RetryBaseDelay time.Duration

	// KeepStaleTickets keeps expired kwscode/kwssectoken cookies on the wire.
	// The default drops them, because a real browser deletes expired cookies
	// and never sends them; keeping them is a signal no browser produces.
	KeepStaleTickets bool

	// DisableSigning stops __NS_hxfalcon from being attached. It exists for
	// offline diagnostics only.
	DisableSigning bool
}

// Client talks to the live site.
//
// It is safe for concurrent use. A single Client owns one signing session, one
// credential state and one rate limiter, so concurrent calls share them.
type Client struct {
	http    *http.Client
	profile Profile
	cookies *cookieState
	source  CookieSource
	// signer covers the live site; wwwSigner covers www and uses a different
	// engine build, so the two must not share counters.
	signer    *sign.FalconSigner
	wwwSigner *sign.FalconSigner
	limiter   *Limiter

	credentialed   bool
	skipUserInfo   bool
	maxRetries     int
	retryBase      time.Duration
	disableSigning bool
}

// Response preserves bytes received from the server, including error responses.
type Response struct {
	URL        string
	StatusCode int
	Header     http.Header
	Body       []byte
}

// StatusError reports a non-2xx response.
type StatusError struct {
	Endpoint   string
	StatusCode int
}

func (e *StatusError) Error() string {
	return fmt.Sprintf("kuaishou %s returned HTTP %d", e.Endpoint, e.StatusCode)
}

// NewClient creates a reusable client.
func NewClient(config Config) (*Client, error) {
	if config.Timeout < 0 {
		return nil, fmt.Errorf("timeout must be positive")
	}
	timeout := config.Timeout
	if timeout == 0 {
		timeout = 20 * time.Second
	}
	if strings.ContainsAny(config.Cookie, "\r\n") {
		return nil, fmt.Errorf("cookie must be a single line")
	}

	transport := config.Transport
	if transport == nil {
		built, err := ChromeTransport(config.ProxyAddr)
		if err != nil {
			return nil, err
		}
		transport = built
	}

	source := config.CookieSource
	if source == nil {
		source = StaticCookie(config.Cookie)
	}

	retryBase := config.RetryBaseDelay
	if retryBase <= 0 {
		retryBase = 500 * time.Millisecond
	}
	if config.MaxRetries < 0 {
		return nil, fmt.Errorf("MaxRetries must not be negative")
	}

	client := &Client{
		http: &http.Client{
			Timeout:   timeout,
			Transport: transport,
			CheckRedirect: func(req *http.Request, via []*http.Request) error {
				// Do not forward account cookies to another host or a
				// plaintext URL.
				if req.URL.Scheme != "https" ||
					(req.URL.Host != "live.kuaishou.com" && req.URL.Host != "www.kuaishou.com") {
					return http.ErrUseLastResponse
				}
				if len(via) >= 10 {
					return http.ErrUseLastResponse
				}
				return nil
			},
		},
		profile:        config.Profile.normalized(),
		cookies:        newCookieState("", time.Now()),
		source:         source,
		signer:         sign.NewFalconSigner(sign.WithSDKVersion(sign.SDKVersionLive)),
		wwwSigner:      sign.NewFalconSigner(sign.WithSDKVersion(sign.SDKVersionWW)),
		limiter:        NewLimiter(config.RequestsPerSecond, config.Burst),
		credentialed:   config.Cookie != "" || config.CookieSource != nil,
		skipUserInfo:   config.SkipUserInfo,
		maxRetries:     config.MaxRetries,
		retryBase:      retryBase,
		disableSigning: config.DisableSigning,
	}
	client.cookies.keepStale = config.KeepStaleTickets
	return client, nil
}

// CookieHealth reports the freshness of the current credential, so a caller can
// warn the user before requests start being challenged.
func (c *Client) CookieHealth() CookieHealth {
	return c.cookies.health(time.Now())
}

var uidPattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func normalizeRoomURL(roomURL string) (string, string, error) {
	parsed, err := url.Parse(strings.TrimSpace(roomURL))
	if err != nil || parsed.Scheme != "https" || parsed.Host != "live.kuaishou.com" || parsed.User != nil {
		return "", "", fmt.Errorf("room URL must use https://live.kuaishou.com/u/<uid> or /profile/<uid>")
	}
	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) != 2 || (parts[0] != "u" && parts[0] != "profile") || !uidPattern.MatchString(parts[1]) {
		return "", "", fmt.Errorf("unsupported room path; expected /u/<uid> or /profile/<uid>")
	}
	return origin + "/" + parts[0] + "/" + parts[1], parts[1], nil
}

// requestSpec describes one call in terms the transport layer understands.
type requestSpec struct {
	method string
	// base is the site origin; empty means the live site.
	base   string
	path   string
	rawURL string
	query  sign.Object
	// body is the JSON request body. It is kept as an ordered sign.Object so
	// the bytes on the wire and the bytes that were signed cannot diverge.
	body sign.Object
	// sendBody distinguishes "no body" from an empty JSON object: the
	// recommendation feed sends a literal "{}" on continuations but a
	// zero-length body on the first page.
	sendBody bool
	kind     requestKind
	referer  string
}

// site returns the origin this request targets.
func (s requestSpec) site() string {
	if s.base != "" {
		return s.base
	}
	return origin
}

// do issues the request, pacing it and retrying retryable failures with
// exponential backoff. Each attempt is re-signed: a signature carries its own
// timestamp, so replaying one is also a signal.
func (c *Client) do(ctx context.Context, spec requestSpec) (*Response, error) {
	var (
		lastResponse *Response
		lastErr      error
	)
	for attempt := 1; attempt <= c.maxRetries+1; attempt++ {
		if attempt > 1 {
			if err := sleepContext(ctx, backoffDelay(c.retryBase, 30*time.Second, attempt-1)); err != nil {
				return lastResponse, err
			}
		}
		if err := c.limiter.Wait(ctx); err != nil {
			return lastResponse, err
		}
		response, err := c.attempt(ctx, spec)
		if response != nil {
			lastResponse = response
		}
		if err == nil {
			return response, nil
		}
		lastErr = err
		if !retryableError(err) {
			return lastResponse, err
		}
	}
	return lastResponse, lastErr
}

func (c *Client) attempt(ctx context.Context, spec requestSpec) (*Response, error) {
	cookie, err := c.refreshCookie(ctx)
	if err != nil {
		return nil, err
	}

	endpoint, err := c.buildEndpoint(spec)
	if err != nil {
		return nil, err
	}

	referer := spec.referer
	if referer == "" {
		referer = spec.site() + "/"
	}
	header := c.profile.header(spec.kind, spec.method, referer, c.cookies.kww(), spec.site())
	if cookie != "" {
		header.Set("Cookie", cookie)
	}

	var payload io.Reader
	if spec.sendBody {
		// The same ordered Object produced the signature, so the bytes signed
		// and the bytes sent cannot disagree.
		payload = strings.NewReader(sign.JSONStringify(spec.body))
	}
	request, err := http.NewRequestWithContext(ctx, spec.method, endpoint, payload)
	if err != nil {
		return nil, err
	}
	request.Header = header

	raw, err := c.http.Do(request)
	if err != nil {
		return nil, fmt.Errorf("request failed: %w", err)
	}
	defer raw.Body.Close()

	result := &Response{
		URL:        raw.Request.URL.String(),
		StatusCode: raw.StatusCode,
		Header:     raw.Header.Clone(),
	}
	body, readErr := readBody(raw)
	result.Body = body
	if readErr != nil {
		return result, readErr
	}

	if err := classifyRisk(spec.path, raw.StatusCode, spec.site() != wwwOrigin, body); err != nil {
		return result, err
	}
	if raw.StatusCode < 200 || raw.StatusCode >= 300 {
		return result, &StatusError{Endpoint: spec.path, StatusCode: raw.StatusCode}
	}
	return result, nil
}

// refreshCookie pulls the current credential and renders the header value.
func (c *Client) refreshCookie(ctx context.Context) (string, error) {
	raw, err := c.source.Cookie(ctx)
	if err != nil {
		return "", fmt.Errorf("cookie source: %w", err)
	}
	now := time.Now()
	c.cookies.update(raw, now)
	return c.cookies.header(now), nil
}

// buildEndpoint assembles the URL, attaching a fresh signature when the
// endpoint requires one.
func (c *Client) buildEndpoint(spec requestSpec) (string, error) {
	if spec.rawURL != "" {
		return spec.rawURL, nil
	}

	var signature string
	if !c.disableSigning {
		var value string
		var err error
		if spec.site() == wwwOrigin {
			if sign.WWNeedsSignature(spec.path) {
				value, err = c.wwwSigner.Sign(sign.Params{
					Path:        spec.path,
					Method:      spec.method,
					Query:       spec.query,
					Body:        spec.body,
					ContentType: "application/json",
					// The www engine omits form/requestBody when they would be
					// empty; /rest/v/profile/get only verifies that way.
					OmitEmptyBody: true,
				})
			}
		} else if sign.LiveNeedsSignature(spec.path) {
			value, err = c.signer.Sign(sign.Params{
				Path:        sign.LiveSignPath(spec.path),
				Method:      spec.method,
				Query:       spec.query,
				Body:        spec.body,
				ContentType: "application/json",
			})
		}
		if err != nil {
			return "", fmt.Errorf("sign %s: %w", spec.path, err)
		}
		signature = value
	}

	var b strings.Builder
	b.Grow(256)
	b.WriteString(spec.site())
	b.WriteString(spec.path)
	separator := byte('?')
	write := func(key, value string) {
		b.WriteByte(separator)
		separator = '&'
		b.WriteString(escapeQuery(key))
		b.WriteByte('=')
		b.WriteString(escapeQuery(value))
	}
	for _, member := range spec.query {
		write(member.Key, sign.ToString(member.Value))
	}
	if signature != "" {
		write("__NS_hxfalcon", signature)
		write("caver", sign.Caver)
	}
	return b.String(), nil
}

// escapeQuery percent-encodes like encodeURIComponent: everything except the
// unreserved set is escaped, so a signature keeps its "$" instead of becoming
// "%24" the way url.Values would produce.
func escapeQuery(value string) string {
	const unreserved = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789-_.!~*'()" +
		// axios restores these after encodeURIComponent, and the signature
		// value itself contains "$", so escaping them would change the wire
		// form the browser produces.
		":$,[]"
	var b strings.Builder
	b.Grow(len(value))
	for i := 0; i < len(value); i++ {
		ch := value[i]
		if strings.IndexByte(unreserved, ch) >= 0 {
			b.WriteByte(ch)
			continue
		}
		fmt.Fprintf(&b, "%%%02X", ch)
	}
	return b.String()
}

// retryableError decides whether another attempt can plausibly succeed.
func retryableError(err error) bool {
	if err == nil {
		return false
	}
	if errors.Is(err, ErrRiskControl) || errors.Is(err, ErrRateLimited) {
		return false
	}
	if errors.Is(err, ErrUnsupportedEncoding) {
		return false
	}
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}
	var status *StatusError
	if errors.As(err, &status) {
		return status.StatusCode >= http.StatusInternalServerError
	}
	var rejected *GraphQLError
	if errors.As(err, &rejected) {
		return false
	}
	return true
}

// GetUserInfo returns the user's name and live status, without fetching stream
// URLs. On error it returns partial information, including any received
// response. A nil IsLive means unknown, not offline.
func (c *Client) GetUserInfo(ctx context.Context, uid string) (*UserInfo, error) {
	info := &UserInfo{}
	uid = strings.TrimSpace(uid)
	if !uidPattern.MatchString(uid) {
		return info, fmt.Errorf("uid must contain only letters, digits, underscores or hyphens")
	}
	resp, err := c.do(ctx, requestSpec{
		method:  http.MethodGet,
		path:    "/live_api/baseuser/userinfo/byid",
		query:   sign.Object{{Key: "principalId", Value: uid}},
		kind:    kindXHR,
		referer: origin + "/",
	})
	info.Response = resp
	if resp == nil {
		return info, err
	}
	// A business challenge still arrives with a usable 200 body, so the anchor
	// name in it is worth keeping. An HTTP error status does not: the body is
	// then an error page, and trusting its contents would report a name the
	// platform never asserted.
	usable := err == nil || IsRiskControl(err) || IsRateLimited(err)
	if !usable {
		return info, err
	}
	user, parseErr := parseUserInfo(resp.Body)
	if user != nil {
		info.Name, info.IsLive = user.Name, user.IsLive
	}
	if err != nil {
		return info, err
	}
	return info, parseErr
}

// FetchLive returns the broadcaster, live status, poster and all available
// FLV/HLS URLs.
//
// With a cookie it checks user status first, unless Config.SkipUserInfo is set.
// Errors retain partial data and received responses. It does not test CDN
// playback.
func (c *Client) FetchLive(ctx context.Context, roomURL string) (*LiveInfo, error) {
	info := &LiveInfo{LiveURL: roomURL}
	normalized, uid, err := normalizeRoomURL(roomURL)
	if err != nil {
		return info, err
	}
	info.LiveURL = normalized

	if !c.skipUserInfo && c.credentialed {
		user, err := c.GetUserInfo(ctx, uid)
		if user.Response != nil {
			info.Responses = append(info.Responses, user.Response)
		}
		info.AnchorName = user.Name
		if err != nil {
			return info, fmt.Errorf("user info: %w", err)
		}
		if user.IsLive != nil && !*user.IsLive {
			info.IsLive = user.IsLive
			return info, nil
		}
	}

	resp, err := c.do(ctx, requestSpec{
		method:  http.MethodGet,
		rawURL:  normalized,
		kind:    kindDocument,
		referer: origin + "/",
	})
	if resp != nil {
		info.Responses = append(info.Responses, resp)
	}
	if err != nil {
		return info, fmt.Errorf("room page: %w", err)
	}

	parsed, err := ParseLive(resp.Body, normalized)
	parsed.Responses = info.Responses
	if parsed.AnchorName == "" {
		parsed.AnchorName = info.AnchorName
	}
	return parsed, err
}

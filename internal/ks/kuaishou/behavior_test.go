package kuaishou

import (
	"bytes"
	"compress/gzip"
	"compress/zlib"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"
)

func TestCookieDropsExpiredTickets(t *testing.T) {
	const raw = "did=web_1; kwfv1=FP; kwssectoken=SEC; kwscode=CODE; userId=7"
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	state := newCookieState(raw, start)

	fresh := state.header(start.Add(time.Minute))
	for _, want := range []string{"did=web_1", "kwfv1=FP", "kwssectoken=SEC", "kwscode=CODE"} {
		if !strings.Contains(fresh, want) {
			t.Fatalf("fresh header %q lost %q", fresh, want)
		}
	}

	// A browser deletes the pair when it expires, so it must not appear on the
	// wire after the TTL. Sending it is a signal no real browser produces.
	stale := state.header(start.Add(WebweaponTicketTTL))
	if strings.Contains(stale, "kwscode=") || strings.Contains(stale, "kwssectoken=") {
		t.Fatalf("expired tickets must be dropped, got %q", stale)
	}
	if !strings.Contains(stale, "kwfv1=FP") || !strings.Contains(stale, "did=web_1") {
		t.Fatalf("durable cookies must survive, got %q", stale)
	}
}

func TestCookieKeepsStaleWhenConfigured(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	state := newCookieState("kwssectoken=SEC; kwscode=CODE", start)
	state.keepStale = true
	if got := state.header(start.Add(WebweaponTicketTTL)); !strings.Contains(got, "kwscode=CODE") {
		t.Fatalf("KeepStaleTickets must keep the pair, got %q", got)
	}
}

func TestCookieHealth(t *testing.T) {
	start := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	state := newCookieState("kwfv1=FP; kwssectoken=SEC; kwscode=CODE", start)

	health := state.health(start.Add(time.Minute))
	if !health.HasFingerprint || !health.HasTickets || health.TicketsExpired {
		t.Fatalf("unexpected health %+v", health)
	}
	health = state.health(start.Add(2 * WebweaponTicketTTL))
	if !health.TicketsExpired {
		t.Fatalf("tickets should be reported expired, got %+v", health)
	}

	anonymous := newCookieState("", start).health(start)
	if anonymous.HasFingerprint || anonymous.HasTickets || anonymous.TicketsExpired {
		t.Fatalf("anonymous health %+v", anonymous)
	}
}

func TestCookieDuplicatesKeepWireOrder(t *testing.T) {
	state := newCookieState("kwpsecproductname=PCLive; a=1; kwpsecproductname=kuaishou-vision", time.Now())
	header := state.header(time.Now())
	if header != "kwpsecproductname=PCLive; a=1; kwpsecproductname=kuaishou-vision" {
		t.Fatalf("duplicate cookie names and order must be preserved, got %q", header)
	}
	if got := state.value("kwpsecproductname"); got != "kuaishou-vision" {
		t.Fatalf("last duplicate should win on lookup, got %q", got)
	}
}

func TestClassifyRisk(t *testing.T) {
	cases := []struct {
		name              string
		endpoint          string
		status            int
		live              bool
		body              string
		risk, rateLimited bool
		wantCaptchaURL    string
	}{
		{"live challege", "/live_api/baseuser/userinfo/byid", 200, true, `{"data":{"result":2}}`, true, false, ""},
		{"live token present", "/live_api/baseuser/userinfo/byid", 200, true, `{"data":{"result":2,"token":"t"}}`, false, false, ""},
		{"www captcha code", "/rest/v/feed/hot", 200, false, `{"data":{"result":400002,"url":"https://captcha.test/iframe"}}`, true, false, "https://captcha.test/iframe"},
		{"graphql captcha", "/graphql", 200, false, `{"errors":[{"message":"captcha"}],"data":{"captcha":{"url":"https://captcha.test/gql"}}}`, true, false, "https://captcha.test/gql"},
		{"rate limited", "/live_api/liveroom/websocketinfo", 429, true, "", false, true, ""},
		{"ordinary success", "/live_api/baseuser/userinfo/byid", 200, true, `{"data":{"result":1}}`, false, false, ""},
		{"html page", "/u/abc", 200, false, `<html></html>`, false, false, ""},
		{"live code on www endpoint stays business", "/rest/v/feed/hot", 200, false, `{"data":{"result":2}}`, false, false, ""},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			err := classifyRisk(testCase.endpoint, testCase.status, testCase.live, []byte(testCase.body))
			if IsRiskControl(err) != testCase.risk {
				t.Fatalf("risk=%v, want %v (err=%v)", IsRiskControl(err), testCase.risk, err)
			}
			if IsRateLimited(err) != testCase.rateLimited {
				t.Fatalf("rateLimited=%v, want %v (err=%v)", IsRateLimited(err), testCase.rateLimited, err)
			}
			var riskError *RiskError
			if errors.As(err, &riskError) && riskError.CaptchaURL != testCase.wantCaptchaURL {
				t.Fatalf("captcha URL %q, want %q", riskError.CaptchaURL, testCase.wantCaptchaURL)
			}
		})
	}
}

func TestRetryableError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"server error", &StatusError{Endpoint: "/x", StatusCode: 500}, true},
		{"bad request", &StatusError{Endpoint: "/x", StatusCode: 400}, false},
		{"risk control", &RiskError{Endpoint: "/x", Result: 2}, false},
		{"rate limited", &RateLimitError{Endpoint: "/x", StatusCode: 429}, false},
		{"unsupported encoding", ErrUnsupportedEncoding, false},
		{"cancelled", context.Canceled, false},
		{"no error", nil, false},
	}
	for _, testCase := range cases {
		if got := retryableError(testCase.err); got != testCase.want {
			t.Errorf("%s: retryableError = %v, want %v", testCase.name, got, testCase.want)
		}
	}
}

func TestLimiterDisabledAndThrottling(t *testing.T) {
	if NewLimiter(0, 0) != nil {
		t.Fatal("a zero rate must disable the limiter")
	}
	var disabled *Limiter
	if err := disabled.Wait(context.Background()); err != nil {
		t.Fatalf("nil limiter must not block: %v", err)
	}

	slow := NewLimiter(0.001, 1)
	if !slow.Allow() {
		t.Fatal("first token should be available")
	}
	if slow.Allow() {
		t.Fatal("second call should be refused once the burst is spent")
	}

	blocked := NewLimiter(0.001, 1)
	if err := blocked.Wait(context.Background()); err != nil {
		t.Fatalf("first wait should pass: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := blocked.Wait(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("a blocked wait must return the context error, got %v", err)
	}
}

// TestSigningAndHeadersOnTheWire pins the fixes that the old client got wrong:
// a real signature instead of an empty one, no Origin on GET, and kww only on
// XHRs.
func TestSigningAndHeadersOnTheWire(t *testing.T) {
	type recorded struct {
		path   string
		query  string
		origin string
		kww    string
	}
	var seen []recorded

	c := localClient(t, Config{Cookie: "kwfv1=FP; userId=7"}, func(w http.ResponseWriter, r *http.Request) {
		seen = append(seen, recorded{
			path:   r.URL.Path,
			query:  r.URL.Query().Get("__NS_hxfalcon"),
			origin: r.Header.Get("Origin"),
			kww:    r.Header.Get("kww"),
		})
		if strings.Contains(r.URL.Path, "userinfo") {
			io.WriteString(w, `{"data":{"result":1,"userInfo":{"name":"anchor","living":true}}}`)
			return
		}
		io.WriteString(w, livePage)
	})

	if _, err := c.FetchLive(context.Background(), origin+"/u/test"); err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if len(seen) != 2 {
		t.Fatalf("expected an XHR and a document request, got %d", len(seen))
	}

	xhr, document := seen[0], seen[1]
	if !strings.HasPrefix(xhr.query, "HUDR_") {
		t.Fatalf("the precheck must be signed, got %q", xhr.query)
	}
	if xhr.origin != "" {
		t.Fatal("a GET must not carry Origin")
	}
	if xhr.kww != "FP" {
		t.Fatalf("XHR should carry the page kww, got %q", xhr.kww)
	}

	if document.query != "" {
		t.Fatalf("a document navigation is not signed, got %q", document.query)
	}
	if document.kww != "" {
		t.Fatalf("a document navigation must not carry kww, got %q", document.kww)
	}
	if document.origin != "" {
		t.Fatal("a document GET must not carry Origin")
	}
}

// TestSignatureVariesPerRequest proves retries are re-signed rather than
// replayed: the call counter is part of the token.
func TestSignatureVariesPerRequest(t *testing.T) {
	var tokens []string
	c := localClient(t, Config{Cookie: "session=test"}, func(w http.ResponseWriter, r *http.Request) {
		tokens = append(tokens, r.URL.Query().Get("__NS_hxfalcon"))
		io.WriteString(w, `{"data":{"result":1,"userInfo":{"name":"anchor","living":true}}}`)
	})
	for i := 0; i < 2; i++ {
		if _, err := c.GetUserInfo(context.Background(), "test"); err != nil {
			t.Fatalf("call %d: %v", i, err)
		}
	}
	if len(tokens) != 2 || tokens[0] == tokens[1] {
		t.Fatalf("two requests must produce two distinct tokens, got %v", tokens)
	}
}

func TestCookieSourceRefreshes(t *testing.T) {
	values := []string{"kwfv1=ONE", "kwfv1=TWO"}
	index := 0
	c, err := NewClient(Config{CookieSource: cookieSourceFunc(func() string {
		value := values[index]
		if index < len(values)-1 {
			index++
		}
		return value
	})})
	if err != nil {
		t.Fatal(err)
	}
	first, err := c.refreshCookie(context.Background())
	if err != nil || first != "kwfv1=ONE" {
		t.Fatalf("first cookie %q err=%v", first, err)
	}
	second, err := c.refreshCookie(context.Background())
	if err != nil || second != "kwfv1=TWO" {
		t.Fatalf("second cookie %q err=%v", second, err)
	}
}

type cookieSourceFunc func() string

func (f cookieSourceFunc) Cookie(context.Context) (string, error) { return f(), nil }

// TestDefaultTransportIsChromeHandshake pins the default: a client that claims
// to be Chrome must also greet like Chrome. StdTransport is the explicit
// opt-out, not the default.
func TestDefaultTransportIsChromeHandshake(t *testing.T) {
	c, err := NewClient(Config{})
	if err != nil {
		t.Fatal(err)
	}
	transport, ok := c.http.Transport.(*http.Transport)
	if !ok {
		t.Fatalf("default transport is %T, want *http.Transport", c.http.Transport)
	}
	if transport.DialTLSContext == nil {
		t.Fatal("the default transport must run its own TLS handshake")
	}
	if transport.ForceAttemptHTTP2 {
		t.Fatal("HTTP/2 framing is not emulated, so it must stay disabled")
	}

	standard, err := StdTransport("")
	if err != nil {
		t.Fatal(err)
	}
	plain, ok := standard.(*http.Transport)
	if !ok {
		t.Fatalf("StdTransport returned %T", standard)
	}
	if plain.DialTLSContext != nil {
		t.Fatal("StdTransport must use the standard library handshake")
	}
	if !plain.ForceAttemptHTTP2 {
		t.Fatal("StdTransport should keep HTTP/2 available")
	}
}

// TestReadBodyDecodesAdvertisedEncodings covers every encoding the default
// profile advertises; advertising one we cannot read would break bodies.
func TestReadBodyDecodesAdvertisedEncodings(t *testing.T) {
	const payload = "快手 live payload"

	var gzipped bytes.Buffer
	gzipWriter := gzip.NewWriter(&gzipped)
	gzipWriter.Write([]byte(payload))
	gzipWriter.Close()

	var deflated bytes.Buffer
	zlibWriter := zlib.NewWriter(&deflated)
	zlibWriter.Write([]byte(payload))
	zlibWriter.Close()

	var brotlied bytes.Buffer
	brotliWriter := brotli.NewWriter(&brotlied)
	brotliWriter.Write([]byte(payload))
	brotliWriter.Close()

	var compressed bytes.Buffer
	zstdWriter, err := zstd.NewWriter(&compressed)
	if err != nil {
		t.Fatal(err)
	}
	zstdWriter.Write([]byte(payload))
	zstdWriter.Close()

	cases := map[string][]byte{
		"":        []byte(payload),
		"gzip":    gzipped.Bytes(),
		"deflate": deflated.Bytes(),
		"br":      brotlied.Bytes(),
		"zstd":    compressed.Bytes(),
	}
	for encoding, body := range cases {
		response := &http.Response{
			Header: http.Header{},
			Body:   io.NopCloser(bytes.NewReader(body)),
		}
		if encoding != "" {
			response.Header.Set("Content-Encoding", encoding)
		}
		got, err := readBody(response)
		if err != nil {
			t.Fatalf("%s: %v", encoding, err)
		}
		if string(got) != payload {
			t.Fatalf("%s: got %q, want %q", encoding, got, payload)
		}
	}

	unknown := &http.Response{
		Header: http.Header{"Content-Encoding": []string{"snappy"}},
		Body:   io.NopCloser(bytes.NewReader([]byte(payload))),
	}
	if _, err := readBody(unknown); !errors.Is(err, ErrUnsupportedEncoding) {
		t.Fatalf("an unknown encoding must be reported, got %v", err)
	}
}

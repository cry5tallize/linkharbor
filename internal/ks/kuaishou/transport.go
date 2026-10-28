package kuaishou

import (
	"compress/gzip"
	"compress/zlib"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/andybalholm/brotli"
	"github.com/klauspost/compress/zstd"
	utls "github.com/refraction-networking/utls"
)

// ErrUnsupportedEncoding reports a body compressed with an algorithm this
// package cannot decode. It is returned instead of a mangled body.
var ErrUnsupportedEncoding = errors.New("kuaishou: unsupported content encoding")

// maxResponseBytes bounds how much of a response is kept.
const maxResponseBytes = 32 << 20

// ChromeTransport returns a RoundTripper whose TLS handshake matches Chrome's.
//
// It is the default. The standard library's ClientHello is trivially
// distinguishable from a browser, so a request that claims to be Chrome is
// contradicted during the handshake, before any header or payload is inspected.
// Matching the handshake does not make a client invisible; it removes a free
// signal.
//
// Only the TLS layer is emulated, not HTTP/2 framing, so ALPN defaults to
// http/1.1. The live site negotiates HTTP/1.1 for browser and non-browser
// clients alike, so this stays consistent. Pass alpn to override, but a value
// containing "h2" needs a transport that can actually speak it.
func ChromeTransport(proxyAddr string, alpn ...string) (http.RoundTripper, error) {
	if len(alpn) == 0 {
		alpn = []string{"http/1.1"}
	}
	transport, err := baseTransport(proxyAddr)
	if err != nil {
		return nil, err
	}
	dialer := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}

	transport.DialTLSContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		raw, err := dialer.DialContext(ctx, network, addr)
		if err != nil {
			return nil, err
		}
		host, _, err := net.SplitHostPort(addr)
		if err != nil {
			raw.Close()
			return nil, err
		}
		config := &utls.Config{
			ServerName: host,
			NextProtos: alpn,
			MinVersion: tls.VersionTLS12,
		}
		conn := utls.UClient(raw, config, utls.HelloChrome_Auto)
		if err := conn.HandshakeContext(ctx); err != nil {
			raw.Close()
			return nil, fmt.Errorf("utls handshake: %w", err)
		}
		return conn, nil
	}
	return transport, nil
}

// StdTransport returns a RoundTripper using the standard library handshake.
//
// Use it only for diagnostics or when the network path cannot carry an emulated
// handshake, for example a TLS-terminating corporate proxy. Pass it through
// Config.Transport.
func StdTransport(proxyAddr string) (http.RoundTripper, error) {
	transport, err := baseTransport(proxyAddr)
	if err != nil {
		return nil, err
	}
	transport.DialContext = (&net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
	}).DialContext
	transport.ForceAttemptHTTP2 = true
	return transport, nil
}

// baseTransport holds the settings both transports share.
func baseTransport(proxyAddr string) (*http.Transport, error) {
	transport := &http.Transport{
		Proxy:                 http.ProxyFromEnvironment,
		MaxIdleConns:          100,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   10 * time.Second,
		ExpectContinueTimeout: time.Second,
		// Accept-Encoding is set to Chrome's value, so responses are decoded
		// explicitly in readBody instead of relying on the transport, which
		// only decodes when it added the header itself.
		DisableCompression: true,
	}
	if proxyAddr != "" {
		parsed, err := parseProxy(proxyAddr)
		if err != nil {
			return nil, err
		}
		transport.Proxy = http.ProxyURL(parsed)
	}
	return transport, nil
}

func parseProxy(proxyAddr string) (*url.URL, error) {
	if !strings.Contains(proxyAddr, "://") {
		proxyAddr = "http://" + proxyAddr
	}
	parsed, err := url.Parse(proxyAddr)
	if err != nil || parsed.Hostname() == "" {
		return nil, fmt.Errorf("proxy must be an HTTP or HTTPS URL")
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		return nil, fmt.Errorf("proxy must be an HTTP or HTTPS URL")
	}
	return parsed, nil
}

// readBody reads at most maxResponseBytes, decoding every content encoding the
// profile advertises.
func readBody(resp *http.Response) ([]byte, error) {
	var reader io.Reader = resp.Body
	switch encoding := strings.ToLower(strings.TrimSpace(resp.Header.Get("Content-Encoding"))); encoding {
	case "", "identity":
	case "gzip":
		decoded, err := gzip.NewReader(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("gzip: %w", err)
		}
		defer decoded.Close()
		reader = decoded
	case "deflate":
		decoded, err := zlib.NewReader(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("deflate: %w", err)
		}
		defer decoded.Close()
		reader = decoded
	case "br":
		reader = brotli.NewReader(resp.Body)
	case "zstd":
		decoded, err := zstd.NewReader(resp.Body)
		if err != nil {
			return nil, fmt.Errorf("zstd: %w", err)
		}
		defer decoded.Close()
		reader = decoded
	default:
		return nil, fmt.Errorf("%w: %q", ErrUnsupportedEncoding, encoding)
	}

	body, err := io.ReadAll(io.LimitReader(reader, maxResponseBytes+1))
	if err != nil {
		return body, fmt.Errorf("read response: %w", err)
	}
	if len(body) > maxResponseBytes {
		return body[:maxResponseBytes], fmt.Errorf("response exceeds %d bytes", maxResponseBytes)
	}
	return body, nil
}

// Package juliangip acquires HTTP proxies from the Juliang IP postpay API.
package juliangip

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"
)

const DefaultEndpoint = "https://v2.api.juliangip.com/company/postpay/getips"
const maxResponseBytes = 1 << 20

var ErrRequestFailed = errors.New("juliangip API request failed")

// Config contains API credentials and optional fixed proxy credentials.
// Sign is the final signature expected by the API; this package does not derive it.
type Config struct {
	Endpoint          string
	TradeNo           string
	Sign              string
	ProxyType         int
	AutoWhite         bool
	Username          string
	Password          string
	Timeout           time.Duration
	MinInterval       time.Duration
	AllowInsecureHTTP bool
}

// Client is safe for concurrent use. Rate limiting only covers this instance.
type Client struct {
	endpoint    *url.URL
	tradeNo     string
	sign        string
	proxyType   int
	autoWhite   bool
	username    string
	password    string
	http        *http.Client
	minInterval time.Duration
	rateMu      sync.Mutex
	nextRequest time.Time
}

// Proxy is one acquired proxy. Password is intentionally omitted from JSON.
type Proxy struct {
	Address  string `json:"address"`
	Username string `json:"username,omitempty"`
	Password string `json:"-"`
}

// URL returns a validated URL suitable for http.ProxyURL.
func (p Proxy) URL() (*url.URL, error) {
	if (p.Username == "") != (p.Password == "") || strings.ContainsAny(p.Username+p.Password, "\r\n") {
		return nil, fmt.Errorf("proxy username and password must be provided together on one line")
	}
	host, port, err := net.SplitHostPort(strings.TrimSpace(p.Address))
	if err != nil || net.ParseIP(host) == nil {
		return nil, fmt.Errorf("invalid proxy address")
	}
	portNumber, err := strconv.Atoi(port)
	if err != nil || portNumber < 1 || portNumber > 65535 {
		return nil, fmt.Errorf("invalid proxy port")
	}
	u := &url.URL{Scheme: "http", Host: net.JoinHostPort(host, port)}
	if p.Username != "" {
		u.User = url.UserPassword(p.Username, p.Password)
	}
	return u, nil
}

// APIError represents an HTTP or provider business error without exposing credentials.
type APIError struct {
	HTTPStatus int
	Code       int
	Message    string
}

func (e *APIError) Error() string {
	if e.HTTPStatus != 0 && e.HTTPStatus != http.StatusOK {
		return fmt.Sprintf("juliangip HTTP %d", e.HTTPStatus)
	}
	if e.Code != 0 {
		return fmt.Sprintf("juliangip API %d: %s", e.Code, e.Message)
	}
	return "juliangip API request failed"
}

// NewClient validates configuration without calling the provider API.
func NewClient(config Config) (*Client, error) {
	endpoint := strings.TrimSpace(config.Endpoint)
	if endpoint == "" {
		endpoint = DefaultEndpoint
	}
	u, err := url.Parse(endpoint)
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") || u.User != nil {
		return nil, fmt.Errorf("juliangip endpoint must be an HTTP or HTTPS URL")
	}
	if u.Scheme != "https" && !config.AllowInsecureHTTP {
		return nil, fmt.Errorf("juliangip HTTP endpoint requires explicit insecure opt-in")
	}
	if strings.ContainsAny(config.TradeNo, "\r\n") {
		return nil, fmt.Errorf("juliangip trade number is required and must be one line")
	}
	if strings.ContainsAny(config.Sign, "\r\n") {
		return nil, fmt.Errorf("juliangip sign is required and must be one line")
	}
	tradeNo := strings.TrimSpace(config.TradeNo)
	sign := strings.TrimSpace(config.Sign)
	if tradeNo == "" {
		return nil, fmt.Errorf("juliangip trade number is required and must be one line")
	}
	if sign == "" {
		return nil, fmt.Errorf("juliangip sign is required and must be one line")
	}
	if config.ProxyType == 0 {
		config.ProxyType = 1
	}
	if config.ProxyType != 1 {
		return nil, fmt.Errorf("only HTTP proxy type 1 is supported")
	}
	if config.Timeout < 0 || config.MinInterval < 0 {
		return nil, fmt.Errorf("juliangip timeout and minimum interval cannot be negative")
	}
	if config.Timeout == 0 {
		config.Timeout = 10 * time.Second
	}
	if config.MinInterval == 0 {
		config.MinInterval = 100 * time.Millisecond
	}
	if (config.Username == "") != (config.Password == "") || strings.ContainsAny(config.Username+config.Password, "\r\n") {
		return nil, fmt.Errorf("juliangip proxy username and password must be provided together on one line")
	}
	if config.AutoWhite && config.Username != "" {
		return nil, fmt.Errorf("juliangip automatic whitelist and fixed proxy credentials are mutually exclusive")
	}
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// A paid extraction request must not be retried on a stale reused connection.
	transport.DisableKeepAlives = true
	return &Client{
		endpoint: u, tradeNo: tradeNo, sign: sign, proxyType: config.ProxyType,
		autoWhite: config.AutoWhite, username: config.Username, password: config.Password,
		minInterval: config.MinInterval,
		http: &http.Client{
			Timeout:   config.Timeout,
			Transport: transport,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		},
	}, nil
}

// Acquire requests one proxy.
func (c *Client) Acquire(ctx context.Context) (Proxy, error) {
	proxies, err := c.Fetch(ctx, 1)
	if err != nil {
		return Proxy{}, err
	}
	return proxies[0], nil
}

// Fetch requests count proxies. The current product maximum is 200.
func (c *Client) Fetch(ctx context.Context, count int) ([]Proxy, error) {
	if count < 1 || count > 200 {
		return nil, fmt.Errorf("juliangip proxy count must be between 1 and 200")
	}
	if err := c.wait(ctx); err != nil {
		return nil, err
	}
	u := *c.endpoint
	form := u.Query()
	u.RawQuery = ""
	form.Set("trade_no", c.tradeNo)
	form.Set("sign", c.sign)
	form.Set("num", strconv.Itoa(count))
	form.Set("pt", strconv.Itoa(c.proxyType))
	form.Set("result_type", "json")
	form.Set("city", "上海")
	if c.autoWhite {
		form.Set("auto_white", "1")
	} else {
		form.Del("auto_white")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), strings.NewReader(form.Encode()))
	if err != nil {
		return nil, fmt.Errorf("create juliangip request failed")
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.http.Do(req)
	if err != nil {
		if ctx.Err() != nil {
			return nil, errors.Join(ErrRequestFailed, ctx.Err())
		}
		var netErr net.Error
		if errors.As(err, &netErr) && netErr.Timeout() {
			return nil, errors.Join(ErrRequestFailed, context.DeadlineExceeded)
		}
		return nil, ErrRequestFailed
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read juliangip response: %w", err)
	}
	if len(body) > maxResponseBytes {
		return nil, fmt.Errorf("juliangip response exceeds 1 MiB")
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, &APIError{HTTPStatus: resp.StatusCode}
	}
	var envelope struct {
		Code int             `json:"code"`
		Msg  string          `json:"msg"`
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return nil, fmt.Errorf("decode juliangip response: %w", err)
	}
	if envelope.Code != http.StatusOK {
		return nil, &APIError{HTTPStatus: resp.StatusCode, Code: envelope.Code, Message: c.redact(envelope.Msg)}
	}
	var data struct {
		Count     *int            `json:"count"`
		ProxyList json.RawMessage `json:"proxy_list"`
	}
	if err := json.Unmarshal(envelope.Data, &data); err != nil {
		return nil, fmt.Errorf("decode juliangip data: %w", err)
	}
	entries, err := decodeProxyList(data.ProxyList)
	if err != nil {
		return nil, err
	}
	if len(entries) == 0 || data.Count == nil || *data.Count != len(entries) || *data.Count != count {
		return nil, fmt.Errorf("juliangip response contains an inconsistent proxy count")
	}
	proxies := make([]Proxy, 0, len(entries))
	for _, entry := range entries {
		proxy := Proxy{Address: strings.TrimSpace(entry), Username: c.username, Password: c.password}
		if _, err := proxy.URL(); err != nil {
			return nil, fmt.Errorf("juliangip returned %w", err)
		}
		proxies = append(proxies, proxy)
	}
	return proxies, nil
}

func (c *Client) redact(message string) string {
	for _, secret := range []string{c.sign, c.tradeNo, c.username, c.password} {
		if secret != "" {
			message = strings.ReplaceAll(message, secret, "[REDACTED]")
			message = strings.ReplaceAll(message, url.QueryEscape(secret), "[REDACTED]")
		}
	}
	return message
}

func decodeProxyList(raw json.RawMessage) ([]string, error) {
	var entries []string
	if err := json.Unmarshal(raw, &entries); err == nil {
		return entries, nil
	}
	var text string
	if err := json.Unmarshal(raw, &text); err == nil {
		return strings.Fields(text), nil
	}
	return nil, fmt.Errorf("juliangip proxy_list must be a string array or whitespace-separated string")
}

func (c *Client) wait(ctx context.Context) error {
	c.rateMu.Lock()
	wait := time.Until(c.nextRequest)
	if wait < 0 {
		wait = 0
	}
	c.nextRequest = time.Now().Add(wait + c.minInterval)
	c.rateMu.Unlock()
	if wait == 0 {
		return nil
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return errors.Join(errors.New("wait for juliangip rate limit"), ctx.Err())
	case <-timer.C:
		return nil
	}
}

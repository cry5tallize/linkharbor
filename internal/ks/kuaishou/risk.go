package kuaishou

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
)

// Sentinels for the two answers that mean "stop and slow down" rather than
// "try again". Both are terminal for the retry loop: retrying immediately makes
// the next challenge arrive sooner.
var (
	// ErrRiskControl reports a captcha challenge.
	ErrRiskControl = errors.New("kuaishou risk control challenge")
	// ErrRateLimited reports explicit throttling.
	ErrRateLimited = errors.New("kuaishou rate limited")
)

// RiskError describes one challenge. It unwraps to ErrRiskControl, so callers
// can use errors.Is without depending on the concrete type.
type RiskError struct {
	// Endpoint is the path that was challenged.
	Endpoint string
	// StatusCode is the HTTP status, usually 200: the platform answers a
	// challenge with a normal response carrying a business error code.
	StatusCode int
	// Result is the platform business code: 2 on live endpoints, 400002 on www
	// endpoints. Zero when the challenge came from an HTTP status instead.
	Result int
	// CaptchaURL is the challenge page, when the platform supplied one.
	CaptchaURL string
	// Detail is a short, non-sensitive description.
	Detail string
}

func (e *RiskError) Error() string {
	if e.CaptchaURL != "" {
		return fmt.Sprintf("kuaishou risk control on %s (result=%d): captcha required", e.Endpoint, e.Result)
	}
	return fmt.Sprintf("kuaishou risk control on %s (result=%d): %s", e.Endpoint, e.Result, e.Detail)
}

// Unwrap links the concrete error to the sentinel.
func (e *RiskError) Unwrap() error { return ErrRiskControl }

// RateLimitError reports explicit throttling by status code.
type RateLimitError struct {
	Endpoint   string
	StatusCode int
}

func (e *RateLimitError) Error() string {
	return fmt.Sprintf("kuaishou rate limited on %s (HTTP %d)", e.Endpoint, e.StatusCode)
}

// Unwrap links the concrete error to the sentinel.
func (e *RateLimitError) Unwrap() error { return ErrRateLimited }

// IsRiskControl reports whether err is a captcha challenge.
func IsRiskControl(err error) bool { return errors.Is(err, ErrRiskControl) }

// IsRateLimited reports whether err is explicit throttling.
func IsRateLimited(err error) bool { return errors.Is(err, ErrRateLimited) }

// riskProbe models the envelope shared by the www and live endpoints. Both nest
// their business code under data; GraphQL answers carry errors plus a captcha
// node instead.
type riskProbe struct {
	Data struct {
		Result  int    `json:"result"`
		URL     string `json:"url"`
		Token   string `json:"token"`
		Captcha struct {
			URL string `json:"url"`
		} `json:"captcha"`
	} `json:"data"`
	Errors []json.RawMessage `json:"errors"`
}

// classifyRisk inspects a response body for the platform's challenge shapes.
//
// live selects the live semantics, where business code 2 with no token means
// "solve a captcha first". The www code 400002 and the GraphQL captcha node are
// shared by both sites.
func classifyRisk(endpoint string, statusCode int, live bool, body []byte) error {
	if statusCode == http.StatusTooManyRequests {
		return &RateLimitError{Endpoint: endpoint, StatusCode: statusCode}
	}
	if len(body) == 0 {
		return nil
	}
	var probe riskProbe
	if err := json.Unmarshal(body, &probe); err != nil {
		// HTML or another non-JSON payload: not a business challenge.
		return nil
	}
	data := probe.Data
	captchaURL := data.URL
	if captchaURL == "" {
		captchaURL = data.Captcha.URL
	}
	switch {
	case data.Result == 400002:
		return &RiskError{
			Endpoint:   endpoint,
			StatusCode: statusCode,
			Result:     data.Result,
			CaptchaURL: captchaURL,
			Detail:     "captcha challenge",
		}
	case captchaURL != "" && len(probe.Errors) > 0:
		return &RiskError{
			Endpoint:   endpoint,
			StatusCode: statusCode,
			Result:     data.Result,
			CaptchaURL: captchaURL,
			Detail:     "graphql captcha challenge",
		}
	case live && data.Result == 2 && data.Token == "":
		return &RiskError{
			Endpoint:   endpoint,
			StatusCode: statusCode,
			Result:     data.Result,
			Detail:     "live session requires a captcha",
		}
	}
	return nil
}

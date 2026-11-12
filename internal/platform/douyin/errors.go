package douyin

import (
	"errors"
	"fmt"
)

var (
	ErrEmptyCookie   = errors.New("douyin: cookie is empty")
	ErrEmptyResponse = errors.New("douyin: empty response")
	ErrNonJSON       = errors.New("douyin: non-JSON response")
)

// RiskError describes a response that was rejected by Douyin's risk-control
// layer.  The HTTP status is often 200 even when the request failed.
type RiskError struct {
	Kind       string
	Message    string
	LogID      string
	StatusCode int
	Body       []byte
}

func (e *RiskError) Error() string {
	if e.LogID != "" {
		return fmt.Sprintf("douyin: %s (logid=%s)", e.Message, e.LogID)
	}
	return "douyin: " + e.Message
}

func (e *RiskError) Unwrap() error {
	switch e.Kind {
	case "empty":
		return ErrEmptyResponse
	case "non_json", "challenge":
		return ErrNonJSON
	default:
		return nil
	}
}

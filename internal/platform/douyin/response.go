package douyin

import (
	"encoding/json"
	"net/textproto"
	"strings"
)

// Response is a transport-independent view of an HTTP response.  Callers that
// need typed data can call JSON; callers that want to stay schema-free can
// read Raw directly.
type Response struct {
	StatusCode int
	Header     map[string][]string
	Raw        []byte
}

// JSON unmarshals the response body.
func (r Response) JSON(v any) error {
	return json.Unmarshal(r.Raw, v)
}

func (r Response) String() string { return string(r.Raw) }

// HeaderGet returns the first header value, case-insensitively.
func (r Response) HeaderGet(name string) string {
	values := r.HeaderValues(name)
	if len(values) > 0 {
		return values[0]
	}
	return ""
}

// HeaderValues returns every value for a header, case-insensitively.
func (r Response) HeaderValues(name string) []string {
	if r.Header == nil {
		return nil
	}
	key := textproto.CanonicalMIMEHeaderKey(name)
	if values, ok := r.Header[key]; ok {
		return values
	}
	for k, values := range r.Header {
		if strings.EqualFold(k, name) {
			return values
		}
	}
	return nil
}

// LogID returns X-Tt-Logid when present.
func (r Response) LogID() string {
	if v := r.HeaderGet("X-Tt-Logid"); v != "" {
		return v
	}
	return r.HeaderGet("X-Tt-LogID")
}

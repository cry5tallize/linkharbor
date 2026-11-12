package douyin

// headerPair is a single ordered header entry.
type headerPair struct {
	name  string
	value string
}

// Headers is an insertion-ordered header collection.  The transport consumes
// Names() to emit headers in the same order as a Chrome XHR.
type Headers struct {
	pairs []headerPair
	index map[string]int
}

func NewHeaders() *Headers {
	return &Headers{index: make(map[string]int)}
}

func (h *Headers) Set(name, value string) *Headers {
	if h.index == nil {
		h.index = make(map[string]int)
	}
	if i, ok := h.index[name]; ok {
		h.pairs[i].value = value
		return h
	}
	h.index[name] = len(h.pairs)
	h.pairs = append(h.pairs, headerPair{name: name, value: value})
	return h
}

func (h *Headers) Get(name string) string {
	if h == nil || h.index == nil {
		return ""
	}
	if i, ok := h.index[name]; ok {
		return h.pairs[i].value
	}
	return ""
}

func (h *Headers) Pairs() []headerPair { return h.pairs }

func (h *Headers) Names() []string {
	out := make([]string, len(h.pairs))
	for i, p := range h.pairs {
		out[i] = p.name
	}
	return out
}

// BuildGETHeaders mirrors HeaderBuilder.build(HeaderType.GET) plus the
// optional referer/uifid the API methods add afterwards.
func BuildGETHeaders(fp Fingerprint, referer, uifid string) *Headers {
	h := NewHeaders()
	h.Set("user-agent", fp.UA)
	h.Set("accept", "application/json, text/plain, */*")
	h.Set("sec-ch-ua", fp.SecCHUA)
	h.Set("sec-ch-ua-mobile", "?0")
	h.Set("sec-ch-ua-platform", fp.SecCHUAPlatform)
	h.Set("accept-language", fp.AcceptLanguage)
	h.Set("priority", "u=1, i")
	h.Set("sec-fetch-dest", "empty")
	h.Set("sec-fetch-mode", "cors")
	h.Set("sec-fetch-site", "same-origin")
	if referer != "" {
		h.Set("referer", referer)
	}
	if uifid != "" {
		h.Set("uifid", uifid)
	}
	return h
}

// BuildCreatorHeaders mirrors the small header set used by
// creator.douyin.com's user info endpoint.
func BuildCreatorHeaders(fp Fingerprint, referer string) *Headers {
	h := NewHeaders()
	h.Set("accept", "application/json, text/plain, */*")
	h.Set("accept-language", fp.AcceptLanguage)
	h.Set("referer", referer)
	h.Set("user-agent", fp.UA)
	return h
}

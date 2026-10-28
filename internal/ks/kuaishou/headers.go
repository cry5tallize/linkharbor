package kuaishou

import (
	"net/http"
	"strings"
)

// Profile is the browser identity a Client presents: the header names, values
// and the sets that differ between an XHR and a document navigation.
//
// The distinction matters. A browser sends Origin only on a cross-origin or
// non-GET request and Content-Type only when there is a body, so a GET that
// carries either one is already distinguishable from Chrome before any payload
// is inspected.
type Profile struct {
	UserAgent       string
	AcceptLanguage  string
	SecCHUA         string
	SecCHUAPlatform string

	// AcceptEncoding is advertised verbatim. Every algorithm in the default
	// value is decoded in readBody.
	AcceptEncoding string
}

// ChromeProfile returns the identity this package models.
func ChromeProfile() Profile {
	return Profile{
		UserAgent: "Mozilla/5.0 (Windows NT 10.0; Win64; x64) AppleWebKit/537.36 " +
			"(KHTML, like Gecko) Chrome/152.0.0.0 Safari/537.36",
		AcceptLanguage:  "zh-CN,zh;q=0.9,en;q=0.8,zh-TW;q=0.7,ja;q=0.6",
		SecCHUA:         `"Not)A;Brand";v="8", "Chromium";v="152", "Google Chrome";v="152"`,
		SecCHUAPlatform: `"Windows"`,
		AcceptEncoding:  "gzip, deflate, br, zstd",
	}
}

// normalized fills in defaults so a partially specified Profile stays usable.
func (p Profile) normalized() Profile {
	if p.UserAgent == "" {
		p.UserAgent = ChromeProfile().UserAgent
	}
	if p.AcceptLanguage == "" {
		p.AcceptLanguage = ChromeProfile().AcceptLanguage
	}
	if p.AcceptEncoding == "" {
		p.AcceptEncoding = ChromeProfile().AcceptEncoding
	}
	return p
}

const (
	acceptXHR = "application/json, text/plain, */*"
	acceptDoc = "text/html,application/xhtml+xml,application/xml;q=0.9," +
		"image/avif,image/webp,image/apng,*/*;q=0.8," +
		"application/signed-exchange;v=b3;q=0.7"
)

// requestKind selects the Chrome header set.
type requestKind int

const (
	kindXHR requestKind = iota
	kindDocument
)

// header builds the request headers for one call.
//
// site is the origin the request targets; it decides the Origin header on POST.
// kww is the page-level webweapon snapshot. It is attached to XHRs only: a
// document navigation is not intercepted by the page's axios instance, so a
// real browser never sends it there.
func (p Profile) header(kind requestKind, method, referer, kww, site string) http.Header {
	header := make(http.Header, 12)
	set := func(key, value string) {
		if value != "" {
			header.Set(key, value)
		}
	}

	set("User-Agent", p.UserAgent)
	set("Accept-Language", p.AcceptLanguage)
	set("Accept-Encoding", p.AcceptEncoding)
	set("Referer", referer)

	switch kind {
	case kindDocument:
		set("Accept", acceptDoc)
		set("Sec-Fetch-Dest", "document")
		set("Sec-Fetch-Mode", "navigate")
		set("Sec-Fetch-Site", "none")
		set("Sec-Fetch-User", "?1")
		set("Upgrade-Insecure-Requests", "1")
		set("Cache-Control", "no-cache")
		set("Pragma", "no-cache")
		set("Priority", "u=0, i")
		set("Sec-CH-UA", p.SecCHUA)
		set("Sec-CH-UA-Mobile", "?0")
		set("Sec-CH-UA-Platform", p.SecCHUAPlatform)
	default:
		set("Accept", acceptXHR)
		set("Sec-Fetch-Dest", "empty")
		set("Sec-Fetch-Mode", "cors")
		set("Sec-Fetch-Site", "same-origin")
		set("kww", kww)
		if method != http.MethodGet && method != http.MethodHead {
			set("Content-Type", "application/json")
			set("Origin", site)
		}
	}
	return header
}

// hasHeader reports whether key is present, matching header names
// case-insensitively through the canonical form.
func hasHeader(header http.Header, key string) bool {
	return strings.TrimSpace(header.Get(key)) != ""
}

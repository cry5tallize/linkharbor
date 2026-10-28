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
)

// WorkRef is a parsed reference to one work.
//
// Exactly one of ID and ShortURL is set: the input either already contained a
// photo ID, or it was a share link that still has to be followed.
type WorkRef struct {
	// ID is the photo ID.
	ID string
	// URL is the canonical page address, set whenever ID is known.
	URL string
	// EID is the creator's eid, set when the input URL carried it. The live
	// single-work endpoint accepts it as principalId.
	EID string
	// ShortURL is a share link awaiting resolution.
	ShortURL string
}

// Resolved reports whether the reference already carries a photo ID.
func (r WorkRef) Resolved() bool { return r.ID != "" }

var (
	// A bare photo ID: ASCII letters, digits, underscore or hyphen.
	photoIDPattern = regexp.MustCompile(`^[A-Za-z0-9_-]{6,}$`)
	// A URL inside a share message, stopping at whitespace and at the
	// punctuation Chinese share texts wrap it in.
	shareURLPattern = regexp.MustCompile("https?://[^\\s\"'<>()（）【】、，。；]+")
	// The canonical work path.
	shortVideoPattern = regexp.MustCompile(`/short-video/([A-Za-z0-9_-]+)`)
	// The web share path.
	fwPhotoPattern = regexp.MustCompile(`/fw/photo/([A-Za-z0-9_-]+)`)
	// A path segment that can plausibly be a photo ID. Eids look the same, so
	// only a segment's position tells them apart; this just rejects words.
	photoIDSegment = regexp.MustCompile(`^[A-Za-z0-9_-]{8,}$`)
)

// pathSegments splits a URL path into its non-empty parts.
func pathSegments(path string) []string {
	parts := strings.Split(strings.Trim(path, "/"), "/")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

// isWorkHost reports whether host can serve a work page.
func isWorkHost(host string) bool {
	host = strings.ToLower(host)
	if index := strings.IndexByte(host, ':'); index >= 0 {
		host = host[:index]
	}
	return host == "kuaishou.com" || strings.HasSuffix(host, ".kuaishou.com") ||
		host == "chenzhongtech.com" || strings.HasSuffix(host, ".chenzhongtech.com")
}

// canonicalWorkRef builds the reference for a known photo ID.
func canonicalWorkRef(id, eid string) WorkRef {
	return WorkRef{ID: id, EID: eid, URL: wwwOrigin + "/short-video/" + id}
}

// parseCandidate tries to read a work reference out of one URL.
func parseCandidate(raw string) (WorkRef, bool) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || parsed.Host == "" || !isWorkHost(parsed.Host) {
		return WorkRef{}, false
	}
	if match := shortVideoPattern.FindStringSubmatch(parsed.Path); match != nil {
		return canonicalWorkRef(match[1], ""), true
	}
	if match := fwPhotoPattern.FindStringSubmatch(parsed.Path); match != nil {
		return canonicalWorkRef(match[1], ""), true
	}
	// The live site opens a creator's work at /u/<eid>/<photoId>. Eids and photo
	// IDs look alike, so only the position distinguishes them: a room link has
	// two segments, a work link has three.
	if segments := pathSegments(parsed.Path); len(segments) == 3 &&
		(segments[0] == "u" || segments[0] == "profile") &&
		photoIDSegment.MatchString(segments[2]) {
		return canonicalWorkRef(segments[2], segments[1]), true
	}
	// Share links live on v.kuaishou.com or under /f/; both redirect to the
	// canonical page, so they need one more request.
	if strings.HasPrefix(strings.ToLower(parsed.Hostname()), "v.") || strings.HasPrefix(parsed.Path, "/f/") {
		return WorkRef{ShortURL: parsed.String()}, true
	}
	return WorkRef{}, false
}

// ParseWorkInput extracts a work reference from whatever a user pasted: a page
// URL, a whole share message containing one, a link without a scheme, or a bare
// photo ID.
//
// Accepted page shapes:
//
//	https://www.kuaishou.com/short-video/<photoId>   canonical work page
//	https://live.kuaishou.com/u/<eid>/<photoId>      work opened from the live site
//	https://www.kuaishou.com/fw/photo/<photoId>      web share page
//	https://v.kuaishou.com/<code>                    share link, resolved later
//
// It performs no network access. Share links come back unresolved; call
// ResolveWorkInput to follow them.
func ParseWorkInput(input string) (WorkRef, error) {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return WorkRef{}, errors.New("kuaishou: empty work input")
	}

	var shortURL string
	candidates := shareURLPattern.FindAllString(trimmed, -1)
	// A URL pasted without a scheme does not match the pattern; treat the whole
	// input as a candidate as well.
	candidates = append(candidates, trimmed)
	for _, candidate := range candidates {
		ref, ok := parseCandidate(candidate)
		if !ok {
			// A link pasted without a scheme parses with an empty host.
			ref, ok = parseCandidate("https://" + candidate)
		}
		if !ok {
			continue
		}
		if ref.ID != "" {
			return ref, nil
		}
		if shortURL == "" {
			shortURL = ref.ShortURL
		}
	}
	if shortURL != "" {
		return WorkRef{ShortURL: shortURL}, nil
	}
	if photoIDPattern.MatchString(trimmed) {
		return canonicalWorkRef(trimmed, ""), nil
	}
	return WorkRef{}, fmt.Errorf("kuaishou: no work link or photo ID in %q", trimmed)
}

// ResolveWorkInput parses input and, when it is a share link, follows the
// redirect to recover the photo ID.
//
// Redirects are followed only across Kuaishou hosts and only a few hops: the
// data client deliberately refuses to leave the site, and this resolver keeps
// the same rule.
func (c *Client) ResolveWorkInput(ctx context.Context, input string) (WorkRef, error) {
	ref, err := ParseWorkInput(input)
	if err != nil {
		return ref, err
	}
	if ref.Resolved() {
		return ref, nil
	}
	if err := c.limiter.Wait(ctx); err != nil {
		return ref, err
	}

	client := *c.http
	client.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if !isWorkHost(req.URL.Host) || len(via) >= 5 {
			return http.ErrUseLastResponse
		}
		return nil
	}

	request, err := http.NewRequestWithContext(ctx, http.MethodGet, ref.ShortURL, nil)
	if err != nil {
		return ref, err
	}
	request.Header.Set("User-Agent", c.profile.UserAgent)
	request.Header.Set("Accept", acceptDoc)
	request.Header.Set("Accept-Language", c.profile.AcceptLanguage)

	response, err := client.Do(request)
	if err != nil {
		return ref, fmt.Errorf("kuaishou: resolve %s: %w", ref.ShortURL, err)
	}
	defer response.Body.Close()

	body, _ := io.ReadAll(io.LimitReader(response.Body, 1<<20))

	for _, candidate := range []string{
		response.Request.URL.String(),
		response.Header.Get("Location"),
		shareURLPattern.FindString(string(body)),
	} {
		if candidate == "" {
			continue
		}
		if resolved, ok := parseCandidate(candidate); ok && resolved.ID != "" {
			return resolved, nil
		}
	}
	// Some share pages render the canonical link instead of redirecting.
	if match := shortVideoPattern.FindStringSubmatch(string(body)); match != nil {
		return canonicalWorkRef(match[1], ""), nil
	}
	return ref, fmt.Errorf("kuaishou: could not find a photo ID in %s", ref.ShortURL)
}

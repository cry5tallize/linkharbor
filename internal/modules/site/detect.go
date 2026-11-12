package site

import (
	"net/url"
	"strings"
)

// Hosts each platform serves work links from. A share domain is listed where the
// link still names the platform, even when it needs a redirect to become a work
// reference.
var xhsHosts = []string{"xiaohongshu.com", "xhslink.com", "xhslink.cn"}
var kuaishouHosts = []string{"kuaishou.com", "chenzhongtech.com"}

func hostMatches(host string, domains []string) bool {
	host = strings.ToLower(host)
	if index := strings.IndexByte(host, ':'); index >= 0 {
		host = host[:index]
	}
	for _, domain := range domains {
		if host == domain || strings.HasSuffix(host, "."+domain) {
			return true
		}
	}
	return false
}

// isXHSID reports whether input is the 24-hex note ID 小红书 issues.
func isXHSID(input string) bool {
	if len(input) != 24 {
		return false
	}
	for _, r := range input {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'f' || r >= 'A' && r <= 'F') {
			return false
		}
	}
	return true
}

// isKuaishouID reports whether input has the shape of a Kuaishou photo ID.
//
// This is deliberately the same rule the Kuaishou client applies, so the app and
// the client agree on what is worth a request. It does not prove the ID exists:
// a misspelled one is rejected by the platform, not here.
func isKuaishouID(input string) bool {
	if len(input) < 6 || len(input) > 128 || isXHSID(input) {
		return false
	}
	for _, r := range input {
		if !(r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r == '_' || r == '-') {
			return false
		}
	}
	return true
}

// Detect reports which platform a link or bare ID belongs to.
//
// It looks at the host and the ID shape only; it performs no network access and
// does not validate that the work exists. Unknown means "no platform this build
// can handle", which callers must report rather than guess at.
func Detect(input string) Platform {
	input = strings.TrimSpace(input)
	if input == "" {
		return Unknown
	}
	if isXHSID(input) {
		return XHS
	}
	if parsed, err := url.Parse(input); err == nil && parsed.Host != "" {
		if parsed.User != nil {
			return Unknown
		}
		switch {
		case strings.EqualFold(parsed.Hostname(), "www.douyin.com"), strings.EqualFold(parsed.Hostname(), "douyin.com"), strings.EqualFold(parsed.Hostname(), "v.douyin.com"):
			if _, err := douyinURL(input); err == nil {
				return Douyin
			}
			return Unknown
		case hostMatches(parsed.Host, xhsHosts):
			return XHS
		case hostMatches(parsed.Host, kuaishouHosts):
			return Kuaishou
		}
		return Unknown
	}
	if isKuaishouID(input) {
		return Kuaishou
	}
	return Unknown
}

// ValidNoteID reports whether id could be a note id on any supported platform.
//
// It exists so stored-note lookups do not hardcode the 小红书 shape: a Kuaishou
// photo id is shorter and uses the whole base36 alphabet.
func ValidNoteID(id string) bool {
	return isXHSID(id) || isKuaishouID(id)
}

// ValidNoteIDFor reports whether id is well formed for one platform.
//
// This is the rule to use when the platform is known: each site names its works
// itself, so an id is only meaningful next to the platform that issued it.
func ValidNoteIDFor(platform Platform, id string) bool {
	switch platform {
	case Douyin:
		return douyinWorkID.MatchString(id)
	case XHS:
		return isXHSID(id)
	case Kuaishou:
		return isKuaishouID(id)
	default:
		return false
	}
}

// KuaishouWorkURL renders a work reference as a link that still carries the
// author's eid when there is one.
//
// The shape matters: the live site's /u/<eid>/<photoId> page is the only form
// that names both ids, and the live single-work endpoint refuses an image set
// unless it is given the work's author. A /short-video/<photoId> link is fine for
// a video and fails for an image set, so a reference that has an eid must not be
// flattened into one.
func KuaishouWorkURL(id, eid string) string {
	if id == "" {
		return ""
	}
	if eid != "" {
		return "https://live.kuaishou.com/u/" + eid + "/" + id
	}
	return "https://www.kuaishou.com/short-video/" + id
}

// AuthorRef reads the author id out of a profile link or a bare id.
//
// The 小红书 page is /user/profile/<id>; Kuaishou serves the web profile at
// /profile/<id> and the same author at /u/<id> on the live site. A three-segment
// /u/<id>/<workId> is a work, which must not be mistaken for its author.
func AuthorRef(input string) (Platform, string, bool) {
	input = strings.TrimSpace(input)
	if input == "" {
		return Unknown, "", false
	}
	switch platform := Detect(input); platform {
	case Douyin:
		id, ok := DouyinAuthorID(input)
		return Douyin, id, ok
	case XHS:
		if isXHSID(input) {
			// 小红书 ids are lower-case hex; normalising keeps cache keys and
			// stored snapshots comparable.
			return XHS, strings.ToLower(input), true
		}
		parsed, err := url.Parse(input)
		if err != nil {
			return Unknown, "", false
		}
		segments := strings.Split(strings.Trim(parsed.Path, "/"), "/")
		if len(segments) == 3 && segments[0] == "user" && segments[1] == "profile" && isXHSID(segments[2]) {
			return XHS, strings.ToLower(segments[2]), true
		}
		return Unknown, "", false
	case Kuaishou:
		if isKuaishouID(input) {
			return Kuaishou, input, true
		}
		parsed, err := url.Parse(input)
		if err != nil {
			return Unknown, "", false
		}
		segments := strings.Split(strings.Trim(parsed.Path, "/"), "/")
		if len(segments) == 2 && (segments[0] == "profile" || segments[0] == "u") && isKuaishouID(segments[1]) {
			return Kuaishou, segments[1], true
		}
		return Unknown, "", false
	default:
		return Unknown, "", false
	}
}

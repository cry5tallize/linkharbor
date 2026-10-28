package sign

import "strings"

// LiveSignaturePaths maps a live_api path to the gateway path the engine signs.
//
// The browser signs the /rest/k/* path and then requests the /live_api/* path.
// Signing the visible path produces a syntactically valid token that the server
// rejects, so the mapping is part of the algorithm, not a cosmetic detail.
var LiveSignaturePaths = map[string]string{
	"/live_api/baseuser/userinfo/sensitive":       "/rest/k/user/info/sensitive",
	"/live_api/search/author":                     "/rest/k/live/search/user",
	"/live_api/comment/list":                      "/rest/k/photo/comment/list",
	"/live_api/search/overview":                   "/rest/k/live/search",
	"/live_api/search/category":                   "/rest/k/live/game/search/category",
	"/live_api/search/liveStream":                 "/rest/k/live/game/search/liveStream",
	"/live_api/profile/public":                    "/rest/k/feed/profile",
	"/live_api/profile/private":                   "/rest/k/feed/profile",
	"/live_api/profile/liked":                     "/rest/k/feed/liked",
	"/live_api/web/header/searchHotUserListQuery": "/rest/k/live/search/hot",
	"/live_api/web/header/searchSuggestQuery":     "/rest/k/live/search/suggest",
	"/live_api/liveroom/websocketinfo":            "/rest/k/live/websocket/info",
	"/live_api/profileInterestMask/list":          "/rest/k/pc-live/author/category",
	"/live_api/profile/feedbyid":                  "/rest/k/photo",
	"/live_api/profile/likestatus":                "/rest/k/photo",
	"/live_api/playback/list":                     "/rest/k/playback/product/list",
	"/live_api/baseuser/author/checkfollow":       "/rest/k/user/info",
	"/live_api/baseuser/userinfo/byid":            "/rest/k/user/info",
	"/live_api/baseuser/userLogin":                "/rest/k/user/info",
	"/live_api/follow/all":                        "/rest/k/live/relation/follower",
	"/live_api/gameboard/list":                    "/rest/k/pc-live/live/getByGame",
	"/live_api/home/more":                         "/rest/k/pc-live/labels/switch",
	"/live_api/playback/detail":                   "/rest/k/playback/product/play",
	"/live_api/liveroom/like":                     "/rest/k/live/like",
	"/live_api/liveroom/status":                   "/rest/wd/live/liveStream/status",
	"/live_api/non-gameboard/list":                "/rest/k/pc-live/live/synthesize",
	"/live_api/playback/download":                 "/rest/k/material/download",
	"/live_api/profile/interestlist":              "/rest/k/pc-live/author/profile/reco",
}

// WWNeedsSignaturePaths lists the www endpoints that require __NS_hxfalcon.
// Every other /rest/v/* endpoint works with cookies alone.
var WWNeedsSignaturePaths = map[string]struct{}{
	"/rest/v/profile/get":          {},
	"/rest/v/profile/user/v2":      {},
	"/rest/v/search/user":          {},
	"/rest/v/search/feed":          {},
	"/rest/v/profile/feed":         {},
	"/rest/v/feed/hot":             {},
	"/rest/v/feed/liked":           {},
	"/rest/v/collect/list":         {},
	"/rest/v/profile/private/list": {},
}

// pathOnly strips a query string.
func pathOnly(value string) string {
	if index := strings.IndexByte(value, '?'); index >= 0 {
		return value[:index]
	}
	return value
}

// LiveNeedsSignature reports whether a live_api request must carry
// __NS_hxfalcon.
func LiveNeedsSignature(path string) bool {
	_, ok := LiveSignaturePaths[pathOnly(path)]
	return ok
}

// LiveSignPath returns the path the signature is computed over. Unknown paths
// are returned unchanged so a caller can still sign them if it has evidence.
func LiveSignPath(path string) string {
	stripped := pathOnly(path)
	if mapped, ok := LiveSignaturePaths[stripped]; ok {
		return mapped
	}
	return stripped
}

// WWNeedsSignature reports whether a www request must carry __NS_hxfalcon.
func WWNeedsSignature(path string) bool {
	_, ok := WWNeedsSignaturePaths[pathOnly(path)]
	return ok
}

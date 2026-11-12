package userspace

import (
	"context"

	"github.com/cry5tallize/linkharbor/internal/cachex"
	"github.com/cry5tallize/linkharbor/internal/content"
	"github.com/cry5tallize/linkharbor/internal/modules/accounts"
	"github.com/cry5tallize/linkharbor/internal/modules/search"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
)

type Kind int8

const (
	Unknown   Kind = 0
	Posted    Kind = 1
	Collected Kind = 2
)

func (k Kind) String() string {
	if k == Posted {
		return "posted"
	}
	if k == Collected {
		return "collected"
	}
	return "unknown"
}

// Input carries the author link; the service derives the platform from it rather
// than trusting a caller-supplied value.
type Input struct {
	RequestID         string `json:"request_id"`
	AccountID         string `json:"account_id"`
	CredentialVersion int64  `json:"credential_version"`
	UserURL           string `json:"user_url"`
	Kind              Kind   `json:"kind"`
}
type ProfileInput struct {
	AccountID         string `json:"account_id"`
	CredentialVersion int64  `json:"credential_version"`
	UserURL           string `json:"user_url"`
	Refresh           bool   `json:"refresh"`
}
type Profile struct {
	User        content.UserProfile `json:"user"`
	Platform    site.Platform       `json:"platform"`
	CacheHit    bool                `json:"cache_hit"`
	FetchedAtMS int64               `json:"fetched_at_ms"`
	ExpiresAtMS int64               `json:"expires_at_ms"`
}
type Page struct {
	SessionID   string               `json:"session_id"`
	UserID      string               `json:"user_id"`
	Platform    site.Platform        `json:"platform"`
	Kind        Kind                 `json:"kind"`
	Page        int                  `json:"page"`
	Items       []content.SearchCard `json:"items"`
	HasMore     bool                 `json:"has_more"`
	Total       *int64               `json:"total"`
	Warnings    []string             `json:"warnings"`
	LimitReason string               `json:"limit_reason"`
	CacheHit    bool                 `json:"cache_hit"`
	FetchedAtMS int64                `json:"fetched_at_ms"`
	ExpiresAtMS int64                `json:"expires_at_ms"`
	LoadedPages int                  `json:"loaded_pages"`
}
type RequestMetrics struct {
	Kind       string `json:"kind"`
	Requests   int64  `json:"requests"`
	Failures   int64  `json:"failures"`
	Completed  int64  `json:"completed"`
	AverageMS  int64  `json:"average_ms"`
	DurationMS int64  `json:"duration_ms"`
}
type CacheMetrics struct {
	Algorithm         string           `json:"algorithm"`
	TTLMS             int64            `json:"ttl_ms"`
	ProfileCapacity   int              `json:"profile_capacity"`
	SessionCapacity   int              `json:"session_capacity"`
	PageCapacity      int              `json:"page_capacity"`
	Profiles          cachex.Stats     `json:"profiles"`
	Sessions          cachex.Stats     `json:"sessions"`
	Pages             cachex.Stats     `json:"pages"`
	CapacityEvictions int64            `json:"capacity_evictions"`
	Expirations       int64            `json:"expirations"`
	Invalidations     int64            `json:"invalidations"`
	Requests          []RequestMetrics `json:"requests"`
}
type AccountSource interface {
	SessionAccount(context.Context, string) (accounts.Account, error)
}
type Fetcher interface {
	// ResolveUser parses an author reference without making network requests.
	ResolveUser(string) (site.Platform, content.UserRef, error)
	Profile(context.Context, site.Platform, string, int64, string) (content.UserProfile, error)
	Fetch(context.Context, site.Platform, string, int64, content.UserRef, Kind, string) (content.UserNotesPage, error)
}
type PageInput = search.PageInput
type Selection = search.Selection

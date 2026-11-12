package search

import (
	"context"
	"github.com/cry5tallize/linkharbor/internal/cachex"
	"github.com/cry5tallize/linkharbor/internal/content"
	"github.com/cry5tallize/linkharbor/internal/modules/accounts"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
)

type Input struct {
	RequestID string `json:"request_id"`
	AccountID string `json:"account_id"`
	Keyword   string `json:"keyword"`
	Sort      string `json:"sort"`
	Kind      int    `json:"kind"`
	Time      int    `json:"time"`
	Range     int    `json:"range"`
}

// Sort values retain the existing search request contract.
const (
	SortGeneral     = "general"
	SortLatest      = "time_descending"
	SortLikes       = "popularity_descending"
	SortComments    = "comment_descending"
	SortCollections = "collect_descending"
)

// FetchOptions describes the page the search module needs. Adapters translate
// these values into their platform's request types.
type FetchOptions struct {
	Cursor            string
	SearchID          string
	Page, PageSize    int
	Sort              string
	Kind, Time, Range int
}
type Page struct {
	Platform    site.Platform        `json:"platform"`
	SessionID   string               `json:"session_id"`
	Page        int                  `json:"page"`
	Items       []content.SearchCard `json:"items"`
	HasMore     bool                 `json:"has_more"`
	LimitReason string               `json:"limit_reason"`
	Warnings    []string             `json:"warnings"`
	CacheHit    bool                 `json:"cache_hit"`
	FetchedAtMS int64                `json:"fetched_at_ms"`
	ExpiresAtMS int64                `json:"expires_at_ms"`
	LoadedPages int                  `json:"loaded_pages"`
}
type CacheMetrics struct {
	Algorithm         string       `json:"algorithm"`
	SessionCapacity   int          `json:"session_capacity"`
	PageCapacity      int          `json:"page_capacity"`
	TTLMS             int64        `json:"ttl_ms"`
	Sessions          cachex.Stats `json:"sessions"`
	Pages             cachex.Stats `json:"pages"`
	CapacityEvictions int64        `json:"capacity_evictions"`
	Expirations       int64        `json:"expirations"`
	Invalidations     int64        `json:"invalidations"`
	RemoteRequests    int64        `json:"remote_requests"`
	RemoteCompleted   int64        `json:"remote_completed"`
	RemoteFailures    int64        `json:"remote_failures"`
	RemoteDurationMS  int64        `json:"remote_duration_ms"`
	RemoteAverageMS   int64        `json:"remote_average_ms"`
}
type PageInput struct {
	SessionID string `json:"session_id"`
	Page      int    `json:"page"`
}
type Selection struct {
	SessionID string   `json:"session_id"`
	NoteIDs   []string `json:"note_ids"`
	RequestID string   `json:"request_id"`
}
type AccountSource interface {
	SessionAccount(context.Context, string) (accounts.Account, error)
}
type Fetcher interface {
	SearchID(context.Context, string, int64) (string, error)
	Fetch(context.Context, string, int64, string, FetchOptions) (content.SearchNotesPage, error)
}

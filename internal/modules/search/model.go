package search

import (
	"context"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/accounts"
	"github.com/cry5tallize/xhs_spider_desktop/internal/xhsapi"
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
type Page struct {
	SessionID   string              `json:"session_id"`
	Page        int                 `json:"page"`
	Items       []xhsapi.SearchCard `json:"items"`
	HasMore     bool                `json:"has_more"`
	LimitReason string              `json:"limit_reason"`
	Warnings    []string            `json:"warnings"`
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
	Fetch(context.Context, string, int64, string, xhsapi.SearchNotesOptions) (xhsapi.SearchNotesPage, error)
}

// Package library projects successfully downloaded files into a read-only
// browsing space. It is a projection over downloads, notes and authors; it
// never downloads, deletes or moves a file.
package library

import (
	"context"
	"errors"

	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/downloads"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
)

// MediaFilter is the broad media grouping offered by the gallery toolbar.
type MediaFilter int8

const (
	FilterAll       MediaFilter = 0
	FilterImages    MediaFilter = 1
	FilterVideos    MediaFilter = 2
	FilterMotions   MediaFilter = 3
	FilterDocuments MediaFilter = 4
)

// Sort is the file ordering. Every value supports the same keyset cursor.
type Sort int8

const (
	SortRecent  Sort = 0
	SortOldest  Sort = 1
	SortLargest Sort = 2
)

// AuthorSort orders the local author cards.
type AuthorSort int8

const (
	AuthorRecent AuthorSort = 0
	AuthorFiles  AuthorSort = 1
)

var (
	ErrNotFound = errors.New("本地作者不存在")
	ErrInvalid  = errors.New("本地空间查询条件无效")
)

// Cursor is an opaque continuation token derived from the last returned row.
// Rank is the sort value, Sequence only matters for file ordering, and ID
// breaks ties so a page boundary never repeats or skips a row.
type Cursor struct {
	Rank     int64  `json:"rank"`
	Sequence int    `json:"sequence"`
	ID       string `json:"id"`
}

type Input struct {
	Limit    int           `json:"limit"`
	Media    MediaFilter   `json:"media"`
	Platform site.Platform `json:"platform"`
	AuthorID string        `json:"author_id"`
	Search   string        `json:"search"`
	Sort     Sort          `json:"sort"`
	After    Cursor        `json:"after"`
}

// Item is one downloaded file, joined with the note and author it belongs to.
// Width, height and format come from the persisted download plan, so the
// masonry can reserve the right space before the bytes arrive.
type Item struct {
	ID             string              `json:"id"`
	TaskID         string              `json:"task_id"`
	NoteID         string              `json:"note_id"`
	SnapshotID     string              `json:"snapshot_id"`
	Title          string              `json:"title"`
	AuthorID       string              `json:"author_id"`
	AuthorName     string              `json:"author_name"`
	AuthorAvatar   string              `json:"author_avatar"`
	Platform       site.Platform       `json:"platform"`
	Kind           downloads.MediaKind `json:"kind"`
	RelativePath   string              `json:"relative_path"`
	AbsolutePath   string              `json:"absolute_path"`
	Bytes          int64               `json:"bytes"`
	Width          *int64              `json:"width"`
	Height         *int64              `json:"height"`
	Format         string              `json:"format"`
	CodecGroup     string              `json:"codec_group"`
	ImageIndex     *int                `json:"image_index"`
	CoverURL       string              `json:"cover_url"`
	Sequence       int                 `json:"sequence"`
	DownloadedAtMS int64               `json:"downloaded_at_ms"`
	CompletedAtMS  int64               `json:"completed_at_ms"`
}

// Facets describe the whole filtered library, not just the loaded page. The
// media counts stay stable while a media tab is selected, matching the note
// library's facet behaviour.
type Facets struct {
	Files     int64 `json:"files"`
	Images    int64 `json:"images"`
	Videos    int64 `json:"videos"`
	Motions   int64 `json:"motions"`
	Documents int64 `json:"documents"`
	Authors   int64 `json:"authors"`
	Bytes     int64 `json:"bytes"`
}

type Page struct {
	Items   []Item `json:"items"`
	HasMore bool   `json:"has_more"`
	Next    Cursor `json:"next"`
	Total   int64  `json:"total"`
	// Bytes and Authors describe the current media-filtered result, while
	// Facets keeps the stable per-media counts used by the tab strip.
	Bytes   int64  `json:"bytes"`
	Authors int64  `json:"authors"`
	Facets  Facets `json:"facets"`
}

// Author is a local author space: everything this machine has saved from one
// creator, with one image file chosen as its cover.
type Author struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	AvatarURL   string        `json:"avatar_url"`
	Platform    site.Platform `json:"platform"`
	Files       int64         `json:"files"`
	Notes       int64         `json:"notes"`
	Images      int64         `json:"images"`
	Videos      int64         `json:"videos"`
	Motions     int64         `json:"motions"`
	Documents   int64         `json:"documents"`
	Bytes       int64         `json:"bytes"`
	LastAtMS    int64         `json:"last_at_ms"`
	CoverFileID string        `json:"cover_file_id"`
	CoverTaskID string        `json:"cover_task_id"`
}

type AuthorInput struct {
	Limit    int           `json:"limit"`
	Platform site.Platform `json:"platform"`
	Search   string        `json:"search"`
	Sort     AuthorSort    `json:"sort"`
	After    Cursor        `json:"after"`
}

type AuthorPage struct {
	Items   []Author `json:"items"`
	HasMore bool     `json:"has_more"`
	Next    Cursor   `json:"next"`
	Total   int64    `json:"total"`
}

// Repository is implemented by storage. Keeping it here lets the service stay
// free of SQL and makes its validation rules directly testable.
type Repository interface {
	LibraryItems(context.Context, Input) (Page, error)
	LibraryAuthors(context.Context, AuthorInput) (AuthorPage, error)
	LibraryAuthor(context.Context, string) (Author, error)
}

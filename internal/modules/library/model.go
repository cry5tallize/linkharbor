// Package library projects downloaded media into a read-only gallery of notes.
// It never downloads, deletes or moves a file.
package library

import (
	"context"
	"errors"

	"github.com/cry5tallize/linkharbor/internal/modules/downloads"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
)

// MediaFilter selects whole works by their dominant media, not individual
// files. Video works still include their downloaded cover image in the viewer.
type MediaFilter int8

const (
	FilterAll     MediaFilter = 0
	FilterImages  MediaFilter = 1
	FilterVideos  MediaFilter = 2
	FilterMotions MediaFilter = 3
)

// WorkKind is the card-level classification of one note.
type WorkKind int8

const (
	WorkImages WorkKind = 1
	WorkVideo  WorkKind = 2
	WorkMotion WorkKind = 3
)

type Sort int8

const (
	SortRecent  Sort = 0
	SortOldest  Sort = 1
	SortLargest Sort = 2
	SortShuffle Sort = 3
)

type AuthorSort int8

const (
	AuthorRecent AuthorSort = 0
	AuthorWorks  AuthorSort = 1
)

var (
	ErrNotFound = errors.New("本地作者不存在")
	ErrInvalid  = errors.New("本地空间查询条件无效")
)

// Cursor is an opaque continuation token. Sequence is reserved for media-level
// ordering and is always zero for work and author pages.
type Cursor struct {
	Rank     int64  `json:"rank"`
	Sequence int    `json:"sequence"`
	ID       string `json:"id"`
}

type Input struct {
	Seed     int64         `json:"seed,omitempty"`
	Limit    int           `json:"limit"`
	Media    MediaFilter   `json:"media"`
	Platform site.Platform `json:"platform"`
	AuthorID string        `json:"author_id"`
	Search   string        `json:"search"`
	Sort     Sort          `json:"sort"`
	After    Cursor        `json:"after"`
}

// Media is one downloaded image, video or live-photo motion inside a work.
type Media struct {
	ID             string              `json:"id"`
	TaskID         string              `json:"task_id"`
	Kind           downloads.MediaKind `json:"kind"`
	RelativePath   string              `json:"relative_path"`
	AbsolutePath   string              `json:"absolute_path"`
	Bytes          int64               `json:"bytes"`
	Width          *int64              `json:"width"`
	Height         *int64              `json:"height"`
	Format         string              `json:"format"`
	CodecGroup     string              `json:"codec_group"`
	ImageIndex     *int                `json:"image_index"`
	Sequence       int                 `json:"sequence"`
	DownloadedAtMS int64               `json:"downloaded_at_ms"`
}

// Work is one note, with every deduplicated media file it produced. The card
// renders CoverMediaID; the viewer walks Media from the dominant item onwards.
type Work struct {
	NoteID         string        `json:"note_id"`
	Title          string        `json:"title"`
	AuthorID       string        `json:"author_id"`
	AuthorName     string        `json:"author_name"`
	AuthorAvatar   string        `json:"author_avatar"`
	Platform       site.Platform `json:"platform"`
	Kind           WorkKind      `json:"kind"`
	CoverURL       string        `json:"cover_url"`
	CoverMediaID   string        `json:"cover_media_id"`
	DownloadedAtMS int64         `json:"downloaded_at_ms"`
	MediaCount     int64         `json:"media_count"`
	ImageCount     int64         `json:"image_count"`
	VideoCount     int64         `json:"video_count"`
	MotionCount    int64         `json:"motion_count"`
	Bytes          int64         `json:"bytes"`
	Media          []Media       `json:"media"`
}

// Facets are work counts, not file counts. The three work kinds are mutually
// exclusive so their sum equals Works.
type Facets struct {
	Works   int64 `json:"works"`
	Images  int64 `json:"images"`
	Videos  int64 `json:"videos"`
	Motions int64 `json:"motions"`
}

type Page struct {
	Items   []Work `json:"items"`
	HasMore bool   `json:"has_more"`
	Next    Cursor `json:"next"`
	Total   int64  `json:"total"`
	// Bytes and Authors describe the current work filter, while Facets keeps
	// the stable per-type counts used by the tab strip.
	Bytes   int64  `json:"bytes"`
	Authors int64  `json:"authors"`
	Facets  Facets `json:"facets"`
}

// Author is a local creator space: works, media totals and the newest image as
// its cover.
type Author struct {
	ID          string        `json:"id"`
	Name        string        `json:"name"`
	AvatarURL   string        `json:"avatar_url"`
	Platform    site.Platform `json:"platform"`
	Works       int64         `json:"works"`
	Images      int64         `json:"images"`
	Videos      int64         `json:"videos"`
	Motions     int64         `json:"motions"`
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

type Repository interface {
	LibraryWorks(context.Context, Input) (Page, error)
	LibraryAuthors(context.Context, AuthorInput) (AuthorPage, error)
	LibraryAuthor(context.Context, string) (Author, error)
}

package workspace

import (
	"context"
	"errors"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/downloads"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/notes"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/parsing"
	"time"
)

type Input struct {
	DayStartMS int64 `json:"day_start_ms"`
	DayEndMS   int64 `json:"day_end_ms"`
}
type Counts struct {
	NoteTotal              int64 `json:"note_total"`
	DownloadActive         int64 `json:"download_active"`
	DownloadAttention      int64 `json:"download_attention"`
	DownloadTodaySucceeded int64 `json:"download_today_succeeded"`
	ParseActive            int64 `json:"parse_active"`
}
type HighlightKind int8

const (
	Download    HighlightKind = 1
	ParseGroup  HighlightKind = 2
	LegacyParse HighlightKind = 3
)

type Highlight struct {
	ID              string           `json:"id"`
	Kind            HighlightKind    `json:"kind"`
	Title           string           `json:"title"`
	NoteID          string           `json:"note_id"`
	SnapshotID      string           `json:"snapshot_id"`
	CoverURL        string           `json:"cover_url"`
	AuthorID        string           `json:"author_id"`
	AuthorName      string           `json:"author_name"`
	AccountID       string           `json:"account_id"`
	UpdatedAtMS     int64            `json:"updated_at_ms"`
	DownloadState   downloads.State  `json:"download_state"`
	CollectionState parsing.State    `json:"collection_state"`
	ParseState      notes.ParseState `json:"parse_state"`
	ItemCount       int64            `json:"item_count"`
	CompletedCount  int64            `json:"completed_count"`
	FailedCount     int64            `json:"failed_count"`
}
type Snapshot struct {
	SampledAtMS     int64           `json:"sampled_at_ms"`
	DayStartMS      int64           `json:"day_start_ms"`
	DayEndMS        int64           `json:"day_end_ms"`
	Counts          Counts          `json:"counts"`
	RecentNotes     []notes.Summary `json:"recent_notes"`
	TaskHighlights  []Highlight     `json:"task_highlights"`
	RecentCompleted []Highlight     `json:"recent_completed"`
}
type Repository interface {
	WorkspaceSnapshot(context.Context, Input) (Snapshot, error)
}
type Service struct{ repository Repository }

func NewService(r Repository) *Service { return &Service{repository: r} }
func (s *Service) Snapshot(ctx context.Context, input Input) (Snapshot, error) {
	if input.DayStartMS < 0 || input.DayEndMS <= input.DayStartMS || input.DayEndMS-input.DayStartMS > 48*time.Hour.Milliseconds() {
		return Snapshot{}, errors.New("概览时间范围无效")
	}
	out, err := s.repository.WorkspaceSnapshot(ctx, input)
	out.SampledAtMS = time.Now().UnixMilli()
	out.DayStartMS, out.DayEndMS = input.DayStartMS, input.DayEndMS
	return out, err
}

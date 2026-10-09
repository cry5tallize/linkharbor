package workspace

import (
	"context"
	"errors"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/covers"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/downloads"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/notes"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/parsing"
	"time"
)

type Input struct {
	DayBoundaries []int64 `json:"day_boundaries,omitempty"`
	DayStartMS    int64   `json:"day_start_ms"`
	DayEndMS      int64   `json:"day_end_ms"`
}
type DayCounts struct {
	StartMS   int64 `json:"start_ms"`
	EndMS     int64 `json:"end_ms"`
	Succeeded int64 `json:"succeeded"`
	Partial   int64 `json:"partial"`
	Failed    int64 `json:"failed"`
	Canceled  int64 `json:"canceled"`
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
	SampledAtMS    int64         `json:"sampled_at_ms"`
	DayStartMS     int64         `json:"day_start_ms"`
	DayEndMS       int64         `json:"day_end_ms"`
	Counts         Counts        `json:"counts"`
	TaskHighlights []Highlight   `json:"task_highlights"`
	Trend          []DayCounts   `json:"trend,omitempty"`
	Composition    *notes.Facets `json:"composition,omitempty"`
	Covers         *covers.Stats `json:"covers,omitempty"`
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
	if len(input.DayBoundaries) > 0 {
		if len(input.DayBoundaries) != 8 {
			return Snapshot{}, errors.New("趋势范围无效")
		}
		for n := 1; n < 8; n++ {
			gap := input.DayBoundaries[n] - input.DayBoundaries[n-1]
			if input.DayBoundaries[n-1] < 0 || gap < 20*time.Hour.Milliseconds() || gap > 28*time.Hour.Milliseconds() {
				return Snapshot{}, errors.New("趋势日期无效")
			}
		}
		if input.DayBoundaries[6] != input.DayStartMS || input.DayBoundaries[7] != input.DayEndMS {
			return Snapshot{}, errors.New("趋势日期与今日不一致")
		}
	}
	out, err := s.repository.WorkspaceSnapshot(ctx, input)
	out.SampledAtMS = time.Now().UnixMilli()
	out.DayStartMS, out.DayEndMS = input.DayStartMS, input.DayEndMS
	return out, err
}

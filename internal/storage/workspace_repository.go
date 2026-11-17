package storage

import (
	"context"
	"database/sql"
	"github.com/cry5tallize/linkharbor/internal/modules/covers"
	"github.com/cry5tallize/linkharbor/internal/modules/notes"
	"github.com/cry5tallize/linkharbor/internal/modules/workspace"
)

func (s *Store) WorkspaceSnapshot(ctx context.Context, input workspace.Input) (workspace.Snapshot, error) {
	out := workspace.Snapshot{TaskHighlights: []workspace.Highlight{}, Trend: []workspace.DayCounts{}, Composition: &notes.Facets{}, Covers: &covers.Stats{}}
	tx, err := s.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	if err = tx.QueryRowContext(ctx, query("workspace/counts"), input.DayStartMS, input.DayEndMS).Scan(&out.Counts.NoteTotal, &out.Counts.DownloadActive, &out.Counts.DownloadAttention, &out.Counts.DownloadTodaySucceeded, &out.Counts.ParseActive); err != nil {
		return out, err
	}
	if err = tx.QueryRowContext(ctx, query("notes/facets"), sql.Named("search", ""), sql.Named("author", ""), sql.Named("exclude_downloaded", false)).Scan(&out.Composition.All, &out.Composition.Images, &out.Composition.Videos, &out.Composition.Live); err != nil {
		return out, err
	}
	if err = tx.QueryRowContext(ctx, query("notes/cover_stats")).Scan(&out.Covers.Count, &out.Covers.Bytes, &out.Covers.Failed); err != nil {
		return out, err
	}
	for n := 0; n+1 < len(input.DayBoundaries); n++ {
		d := workspace.DayCounts{StartMS: input.DayBoundaries[n], EndMS: input.DayBoundaries[n+1]}
		if err = tx.QueryRowContext(ctx, query("workspace/trend"), d.StartMS, d.EndMS).Scan(&d.Succeeded, &d.Partial, &d.Failed, &d.Canceled); err != nil {
			return out, err
		}
		out.Trend = append(out.Trend, d)
	}
	rows, err := tx.QueryContext(ctx, query("workspace/highlights"))
	if err != nil {
		return out, err
	}
	defer rows.Close()
	for rows.Next() {
		var h workspace.Highlight
		if err = rows.Scan(&h.ID, &h.Kind, &h.Title, &h.NoteID, &h.SnapshotID, &h.CoverURL, &h.AuthorID, &h.AuthorName, &h.AccountID, &h.UpdatedAtMS, &h.DownloadState, &h.CollectionState, &h.ParseState, &h.ItemCount, &h.CompletedCount, &h.FailedCount); err != nil {
			return out, err
		}
		out.TaskHighlights = append(out.TaskHighlights, h)
	}
	if err = rows.Err(); err != nil {
		return out, err
	}
	rows.Close()
	return out, tx.Commit()
}

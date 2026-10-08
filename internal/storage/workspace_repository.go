package storage

import (
	"context"
	"database/sql"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/notes"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/workspace"
)

func (s *Store) WorkspaceSnapshot(ctx context.Context, input workspace.Input) (workspace.Snapshot, error) {
	out := workspace.Snapshot{RecentNotes: []notes.Summary{}, TaskHighlights: []workspace.Highlight{}, RecentCompleted: []workspace.Highlight{}}
	tx, err := s.reader.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, query("workspace/counts"), input.DayStartMS, input.DayEndMS).Scan(&out.Counts.NoteTotal, &out.Counts.DownloadActive, &out.Counts.DownloadAttention, &out.Counts.DownloadTodaySucceeded, &out.Counts.ParseActive)
	if err != nil {
		return out, err
	}
	rows, err := tx.QueryContext(ctx, query("workspace/notes"))
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var n notes.Summary
		if err = rows.Scan(&n.ID, &n.AuthorID, &n.AuthorName, &n.AuthorAvatar, &n.AccountID, &n.Kind, &n.RawKind, &n.Title, &n.Description, &n.HasLivePhoto, &n.ImageCount, &n.VideoStreamCount, &n.MotionStreamCount, &n.CoverURL, &n.PublishedAtMS, &n.ModifiedAtMS, &n.FetchedAtMS, &n.SnapshotID); err != nil {
			rows.Close()
			return out, err
		}
		out.RecentNotes = append(out.RecentNotes, n)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return out, err
	}
	for _, name := range []string{"highlights", "completed"} {
		rows, err = tx.QueryContext(ctx, query("workspace/"+name))
		if err != nil {
			return out, err
		}
		for rows.Next() {
			var h workspace.Highlight
			if err = rows.Scan(&h.ID, &h.Kind, &h.Title, &h.NoteID, &h.SnapshotID, &h.CoverURL, &h.AuthorID, &h.AuthorName, &h.AccountID, &h.UpdatedAtMS, &h.DownloadState, &h.CollectionState, &h.ParseState, &h.ItemCount, &h.CompletedCount, &h.FailedCount); err != nil {
				rows.Close()
				return out, err
			}
			if name == "highlights" {
				out.TaskHighlights = append(out.TaskHighlights, h)
			} else {
				out.RecentCompleted = append(out.RecentCompleted, h)
			}
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return out, err
		}
	}
	return out, tx.Commit()
}

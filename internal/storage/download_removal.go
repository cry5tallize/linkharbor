package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/cry5tallize/linkharbor/internal/modules/downloads"
)

// RemoveDownloadRecords never touches the filesystem. Resolve eligibility and
// delete the same IDs inside one transaction, preserving command result order.
func (s *Store) RemoveDownloadRecords(ctx context.Context, ids []string) ([]downloads.CommandResult, error) {
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	rows, err := tx.QueryContext(ctx, query("downloads/delete_candidates"), jsonText(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	states := make(map[string]downloads.State, len(ids))
	for rows.Next() {
		var id string
		var state downloads.State
		if err := rows.Scan(&id, &state); err != nil {
			return nil, err
		}
		states[id] = state
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	results := make([]downloads.CommandResult, len(ids))
	eligible := make([]string, 0, len(ids))
	for i, id := range ids {
		state, exists := states[id]
		results[i] = downloads.CommandResult{ID: id, State: state}
		if !exists {
			continue // Already removed: idempotent success.
		}
		if state < downloads.Succeeded || state > downloads.Canceled {
			results[i].Error = "仅可删除已结束的下载记录，请先取消进行中的任务"
			continue
		}
		eligible = append(eligible, id)
		delete(states, id)
	}
	if len(eligible) > 0 {
		if err := deleteRecords(ctx, tx, eligible); err != nil {
			return nil, err
		}
	}
	return results, tx.Commit()
}

func deleteRecords(ctx context.Context, tx *sql.Tx, ids []string) error {
	selected := jsonText(ids)
	if _, err := tx.ExecContext(ctx, query("downloads/delete_mark"), time.Now().UnixMilli(), selected); err != nil {
		return err
	}
	for _, name := range []string{"delete_history_files", "delete_history", "delete_attempts", "delete_journals", "delete_asset_claims", "delete_note_claims", "delete_files", "delete_metrics", "delete_task"} {
		if _, err := tx.ExecContext(ctx, query("downloads/"+name), selected); err != nil {
			return err
		}
	}
	return nil
}

type removalTarget struct {
	ID       string `json:"id"`
	Root     string `json:"root"`
	Relative string `json:"relative"`
	Target   string `json:"target"`
}

// Preflight every path before the first filesystem mutation. Keep the writer
// transaction open until cleanup finishes so no competing claim can enter.
func sharedDownloadFiles(ctx context.Context, tx *sql.Tx, id, selectedJSON string, items []downloads.Item) (map[string]bool, error) {
	targets := make([]removalTarget, 0, len(items))
	for i := range items {
		item := &items[i]
		root, rel := item.Result.Root, item.Result.RelativePath
		if root == "" || rel == "" {
			continue
		}
		targets = append(targets, removalTarget{
			ID: item.ID, Root: outputKey(root), Target: outputKey(filepath.Join(root, rel)),
			Relative: strings.ReplaceAll(filepath.Clean(rel), "\\", "/"),
		})
	}
	if len(targets) == 0 {
		return nil, nil
	}
	rows, err := tx.QueryContext(ctx, query("downloads/delete_file_shared"),
		sql.Named("selected", selectedJSON), sql.Named("targets", jsonText(targets)), sql.Named("task", id))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	shared := make(map[string]bool, len(targets))
	for rows.Next() {
		var file string
		var retained, claimed bool
		if err := rows.Scan(&file, &retained, &claimed); err != nil {
			return nil, err
		}
		if claimed {
			return nil, errors.New("文件正在被其他任务使用，记录已保留，请稍后重试")
		}
		shared[file] = retained
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(shared) != len(targets) {
		return nil, errors.New("未能核对全部文件，记录已保留")
	}
	return shared, nil
}

// The write transaction prevents a new file claim during inspection and cleanup.
func (s *Store) RemoveDownloadRecord(ctx context.Context, id, selectedJSON string, cleanup func(downloads.Task, downloads.Item, bool) (bool, error)) (downloads.RemovalCounts, error) {
	out := downloads.RemovalCounts{}
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	task, err := scanTask(tx.QueryRowContext(ctx, query("downloads/get"), id))
	if errors.Is(err, downloads.ErrNotFound) {
		return out, nil
	}
	if err != nil {
		return out, err
	}
	out.State = task.State
	if task.State < downloads.Succeeded || task.State > downloads.Canceled {
		return out, errors.New("仅可删除已结束的下载记录，请先取消进行中的任务")
	}
	if cleanup != nil {
		rows, err := tx.QueryContext(ctx, query("downloads/items"), id)
		if err != nil {
			return out, err
		}
		items := []downloads.Item{}
		for rows.Next() {
			item, e := scanDownloadItem(rows)
			if e != nil {
				rows.Close()
				return out, e
			}
			items = append(items, item)
		}
		err = rows.Err()
		rows.Close()
		if err != nil {
			return out, err
		}
		retained, err := sharedDownloadFiles(ctx, tx, id, selectedJSON, items)
		if err != nil {
			return out, err
		}
		for _, item := range items {
			if err := ctx.Err(); err != nil {
				return out, err
			}
			if item.Result.Root == "" || item.Result.RelativePath == "" {
				continue
			}
			shared := retained[item.ID] || item.Result.SkipReason == downloads.SkipFileExists
			removed, e := cleanup(task, item, shared)
			if e != nil {
				return out, fmt.Errorf("文件清理未完成，记录已保留：%w", e)
			}
			if removed {
				out.DeletedFiles++
			} else if shared {
				out.RetainedFiles++
			}
		}
	}
	if err := deleteRecords(ctx, tx, []string{id}); err != nil {
		return out, err
	}
	return out, tx.Commit()
}

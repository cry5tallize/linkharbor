package storage

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/downloads"
	"path/filepath"
	"strings"
	"time"
)

// The write transaction prevents a new file claim during inspection and cleanup.
func (s *Store) RemoveDownloadRecord(ctx context.Context, id string, selected []string, cleanup func(downloads.Task, downloads.Item, bool) (bool, error)) (downloads.RemovalCounts, error) {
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
		for _, item := range items {
			if err := ctx.Err(); err != nil {
				return out, err
			}
			if item.Result.Root == "" || item.Result.RelativePath == "" {
				continue
			}
			var shared, claimed bool
			rel := strings.ReplaceAll(filepath.Clean(item.Result.RelativePath), "\\", "/")
			if err = tx.QueryRowContext(ctx, query("downloads/delete_file_shared"), sql.Named("selected", jsonText(selected)), sql.Named("root", outputKey(item.Result.Root)), sql.Named("relative", rel), sql.Named("target", outputKey(filepath.Join(item.Result.Root, item.Result.RelativePath))), sql.Named("task", id)).Scan(&shared, &claimed); err != nil {
				return out, err
			}
			if claimed {
				return out, errors.New("文件正在被其他任务使用，记录已保留，请稍后重试")
			}
			shared = shared || item.Result.SkipReason == downloads.SkipFileExists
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
	if _, err = tx.ExecContext(ctx, query("downloads/delete_mark"), time.Now().UnixMilli(), id); err != nil {
		return out, err
	}
	for _, name := range []string{"delete_history_files", "delete_history", "delete_attempts", "delete_journals", "delete_asset_claims", "delete_note_claims", "delete_files", "delete_metrics", "delete_task"} {
		if _, err = tx.ExecContext(ctx, query("downloads/"+name), id); err != nil {
			return out, err
		}
	}
	return out, tx.Commit()
}

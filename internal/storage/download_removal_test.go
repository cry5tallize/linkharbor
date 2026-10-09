package storage

import (
	"context"
	"errors"
	"github.com/cry5tallize/xhs_spider_desktop/internal/adapters/mediahttp"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/downloads"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/notes"
	"os"
	"path/filepath"
	"testing"
)

func removalFixture(t *testing.T, s *Store, dir, id string) downloads.Item {
	t.Helper()
	ctx := context.Background()
	d := saveDownloadNote(t, s, notePayloads(t)[0])
	p := downloads.Plan{NoteID: d.Note.ID, SnapshotID: d.Snapshot.ID, Title: id, Config: downloads.Defaults(dir), RelativeDirectory: "saved", Hash: id, Items: []downloads.PlannedItem{{Sequence: 1, Kind: downloads.MediaText, RelativePath: filepath.Join("saved", "note.txt"), AssetKey: "asset", Inline: []byte("downloaded")}}}
	if err := s.CreateDownloadTask(ctx, id, "request-"+id, p); err != nil {
		t.Fatal(err)
	}
	items, err := s.DownloadItems(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	item := items[0]
	e := mediahttp.New()
	defer e.Close()
	part, err := e.Prepare(ctx, p.Config, item, func(downloads.Progress) {}, func(downloads.Attempt) {})
	if err != nil {
		t.Fatal(err)
	}
	result, err := e.Commit(ctx, p.Config, item, part)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.writer.ExecContext(ctx, "UPDATE download_files SET state=5,result_json=? WHERE id=?", jsonText(result), item.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = s.writer.ExecContext(ctx, "UPDATE download_tasks SET state=6 WHERE id=?", id); err != nil {
		t.Fatal(err)
	}
	if _, err = s.writer.ExecContext(ctx, "INSERT INTO download_history(task_id,started_at_ms) VALUES(?,1)", id); err != nil {
		t.Fatal(err)
	}
	if _, err = s.writer.ExecContext(ctx, "INSERT INTO download_history_files(file_id,task_id,state,result_json,updated_at_ms) VALUES(?,?,5,?,1)", item.ID, id, jsonText(result)); err != nil {
		t.Fatal(err)
	}
	item.Result = result
	return item
}
func TestRemoveDownloadRecordModesAndSharedFiles(t *testing.T) {
	for _, mode := range []string{"keep", "delete", "shared", "changed"} {
		t.Run(mode, func(t *testing.T) {
			s := openTestStore(t)
			ctx := context.Background()
			dir := t.TempDir()
			item := removalFixture(t, s, dir, "first")
			if mode == "shared" {
				removalFixture(t, s, dir, "second")
			}
			if mode == "changed" {
				if err := os.WriteFile(filepath.Join(dir, item.RelativePath), []byte("changed content"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			e := mediahttp.New()
			defer e.Close()
			var cleanup func(downloads.Task, downloads.Item, bool) (bool, error)
			if mode != "keep" {
				cleanup = func(_ downloads.Task, i downloads.Item, shared bool) (bool, error) {
					if shared {
						return false, nil
					}
					return e.RemoveResult(ctx, i.Result)
				}
			}
			out, err := s.RemoveDownloadRecord(ctx, "first", []string{"first"}, cleanup)
			if mode == "changed" {
				if err == nil {
					t.Fatal("changed file removed")
				}
				if _, err = s.GetDownloadTask(ctx, "first"); err != nil {
					t.Fatal("failed cleanup lost record", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if _, err = s.GetDownloadTask(ctx, "first"); !errors.Is(err, downloads.ErrNotFound) {
				t.Fatal("record retained", err)
			}
			_, fileErr := os.Stat(filepath.Join(dir, item.RelativePath))
			if mode == "delete" {
				if !errors.Is(fileErr, os.ErrNotExist) || out.DeletedFiles != 1 {
					t.Fatal(out, fileErr)
				}
			} else if fileErr != nil {
				t.Fatal("retained file missing", fileErr)
			}
			if mode == "shared" && out.RetainedFiles != 1 {
				t.Fatal("shared file not reported", out)
			}
			if _, err = s.FindDownloadRequest(ctx, "request-first"); err == nil || errors.Is(err, downloads.ErrNotFound) {
				t.Fatal("deleted request could recreate task", err)
			}
			page, err := s.ListNotes(ctx, notes.ListInput{Limit: 50})
			if err != nil || page.Total != 1 {
				t.Fatal("library changed", page, err)
			}
			if _, err = s.GetSnapshot(ctx, page.Items[0].SnapshotID); err != nil {
				t.Fatal("note snapshot lost", err)
			}
		})
	}
}

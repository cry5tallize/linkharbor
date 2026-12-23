package storage

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/cry5tallize/linkharbor/internal/adapters/mediahttp"
	"github.com/cry5tallize/linkharbor/internal/modules/downloads"
	"github.com/cry5tallize/linkharbor/internal/modules/notes"
)

func TestDownloadBatchRemovalAtomicityAndEligibility(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	dir := t.TempDir()
	file := removalFixture(t, s, dir, "one")
	removalFixture(t, s, dir, "two")
	removalFixture(t, s, dir, "paused")
	if _, err := s.writer.ExecContext(ctx, "UPDATE download_tasks SET state=4 WHERE id='paused'"); err != nil {
		t.Fatal(err)
	}
	ids := []string{"two", "missing", "paused", "one"}
	if _, err := s.writer.ExecContext(ctx, `CREATE TRIGGER block_delete BEFORE DELETE ON download_tasks
		WHEN OLD.id='one' BEGIN SELECT RAISE(ABORT,'blocked'); END`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.RemoveDownloadRecords(ctx, ids); err == nil {
		t.Fatal("expected transaction failure")
	}
	for _, id := range []string{"one", "two"} {
		items, err := s.DownloadItems(ctx, id)
		if err != nil || len(items) != 1 {
			t.Fatalf("rollback lost files for %s: %v", id, err)
		}
	}
	if _, err := s.writer.ExecContext(ctx, "DROP TRIGGER block_delete"); err != nil {
		t.Fatal(err)
	}
	out, err := s.RemoveDownloadRecords(ctx, ids)
	if err != nil || len(out) != 4 || out[0].ID != "two" || out[0].State != downloads.Succeeded ||
		out[1].Error != "" || out[2].Error == "" || out[3].ID != "one" {
		t.Fatal(out, err)
	}
	if _, err := s.GetDownloadTask(ctx, "paused"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"one", "two"} {
		if _, err := s.GetDownloadTask(ctx, id); !errors.Is(err, downloads.ErrNotFound) {
			t.Fatal(id, err)
		}
		if _, err := s.FindDownloadRequest(ctx, "request-"+id); err == nil || errors.Is(err, downloads.ErrNotFound) {
			t.Fatal("missing deletion marker", id, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, file.RelativePath)); err != nil {
		t.Fatal("record-only removal touched disk", err)
	}
}

func TestDownloadSharedFilePreflight(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	dir := t.TempDir()
	first := removalFixture(t, s, dir, "first")
	second := removalFixture(t, s, dir, "second")
	other := first
	other.ID = "other"
	other.Result.RelativePath = "other.txt"
	if _, err := s.writer.ExecContext(ctx, query("downloads/claim_path"), outputKey(filepath.Join(dir, "other.txt")), "second", second.ID); err != nil {
		t.Fatal(err)
	}
	tx, err := s.writer.BeginTx(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback()
	items := []downloads.Item{first, other}
	if _, err := sharedDownloadFiles(ctx, tx, "first", `["first"]`, items); err == nil {
		t.Fatal("missed a claim on the second target")
	}
	other.Result.RelativePath = "unclaimed.txt"
	shared, err := sharedDownloadFiles(ctx, tx, "first", `["first"]`, []downloads.Item{first, other})
	if err != nil || !shared[first.ID] || shared[other.ID] {
		t.Fatal(shared, err)
	}
}

func TestDownloadRemoval200(t *testing.T) {
	ctx := context.Background()
	s := openTestStore(t)
	d := saveDownloadNote(t, s, notePayloads(t)[0])
	plan := downloads.Plan{NoteID: d.Note.ID, SnapshotID: d.Snapshot.ID, Config: downloads.Defaults(t.TempDir()), RelativeDirectory: "saved", Items: []downloads.PlannedItem{{Sequence: 1, Kind: downloads.MediaText}}}
	ids := make([]string, 200)
	for i := range ids {
		ids[i] = fmt.Sprintf("batch-%03d", i)
		plan.Hash = ids[i]
		if err := s.CreateDownloadTask(ctx, ids[i], ids[i], plan); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.writer.ExecContext(ctx, "UPDATE download_tasks SET state=6"); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	results, err := s.RemoveDownloadRecords(ctx, ids)
	t.Logf("200 records: %s", time.Since(start))
	if err != nil || len(results) != len(ids) {
		t.Fatal(err, len(results))
	}
	var count int
	if err := s.reader.QueryRowContext(ctx, "SELECT COUNT(*) FROM download_deleted_tasks").Scan(&count); err != nil || count != 200 {
		t.Fatal(count, err)
	}
}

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
			out, err := s.RemoveDownloadRecord(ctx, "first", jsonText([]string{"first"}), cleanup)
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

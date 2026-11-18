package storage

import (
	"context"
	"database/sql"
	"errors"
	"testing"
	"time"

	"github.com/cry5tallize/linkharbor/internal/content"
	"github.com/cry5tallize/linkharbor/internal/modules/covers"
	"github.com/cry5tallize/linkharbor/internal/modules/downloads"
	"github.com/cry5tallize/linkharbor/internal/modules/notes"
)

func TestVideoCoverQueuedOnlyByVideoDownload(t *testing.T) {
	for _, batch := range []bool{false, true} {
		name := "single"
		if batch {
			name = "batch"
		}
		t.Run(name, func(t *testing.T) {
			s := openTestStore(t)
			ctx := context.Background()
			p := notes.Payload{Note: content.Note{
				ID: "dddddddddddddddddddddddd", Type: "video",
				Video: &content.NoteVideoInfo{CoverVariants: []content.ImageVariant{{URL: "https://cdn.example/poster.jpg"}}},
			}}
			d := notes.NewSnapshot(p)
			if err := s.SaveNoteSnapshot(ctx, "", d, p); err != nil {
				t.Fatal(err)
			}
			if err := s.EnsureCovers(ctx, []string{p.Note.ID}); err != nil {
				t.Fatal(err)
			}
			plan := downloads.Plan{NoteID: p.Note.ID, SnapshotID: d.Snapshot.ID, Config: downloads.Defaults(t.TempDir()), Hash: "plan",
				Items: []downloads.PlannedItem{{Sequence: 1, Kind: downloads.MediaText}}}
			if err := s.CreateDownloadTask(ctx, "text", "text", plan); err != nil {
				t.Fatal(err)
			}
			if r, err := s.ClaimCover(ctx); !errors.Is(err, sql.ErrNoRows) {
				t.Fatalf("parse, browsing, or a text-only task queued a video cover: %+v, %v", r, err)
			}
			// Creating a download from a retained parse must use its own snapshot.
			newer := notes.NewSnapshot(p)
			if err := s.SaveNoteSnapshot(ctx, "", newer, p); err != nil {
				t.Fatal(err)
			}
			plan.Items[0].Kind = downloads.MediaVideo
			var err error
			if batch {
				err = s.CreateDownloadBatch(ctx, downloads.Batch{ID: "batch", TaskIDs: []string{"video"}}, "video", "batch", []downloads.Plan{plan})
			} else {
				err = s.CreateDownloadTask(ctx, "video", "video", plan)
			}
			if err != nil {
				t.Fatal(err)
			}
			if r, err := s.ClaimCover(ctx); err != nil || r.SnapshotID != d.Snapshot.ID || r.NoteID != p.Note.ID {
				t.Fatalf("expected the confirmed download's cover: %+v, %v", r, err)
			}
		})
	}
}

func TestRemovedNoteKeepsSnapshotAndRejectsLateCover(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	p := notePayloads(t)[0]
	d := notes.NewSnapshot(p)
	if err := s.SaveNoteSnapshot(ctx, "", d, p); err != nil {
		t.Fatal(err)
	}
	if p.Note.Type == "video" {
		plan := downloads.Plan{NoteID: p.Note.ID, SnapshotID: d.Snapshot.ID, Config: downloads.Defaults(t.TempDir()), Hash: "video",
			Items: []downloads.PlannedItem{{Sequence: 1, Kind: downloads.MediaVideo}}}
		if err := s.CreateDownloadTask(ctx, "video", "video", plan); err != nil {
			t.Fatal(err)
		}
	}
	record, err := s.ClaimCover(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if err = s.RemoveNotes(ctx, []string{p.Note.ID}); err != nil {
		t.Fatal(err)
	}
	if _, err = s.ClearCovers(ctx, []string{p.Note.ID}); err != nil {
		t.Fatal(err)
	}
	if err = s.FinishCover(ctx, record, covers.Ready, 100, ""); err != nil {
		t.Fatal(err)
	}
	if err = s.EnsureCovers(ctx, []string{p.Note.ID}); err != nil {
		t.Fatal(err)
	}
	var suppressed bool
	var size int64
	if err = s.reader.QueryRowContext(ctx, "SELECT suppressed,bytes FROM note_cover_cache WHERE note_id=?", p.Note.ID).Scan(&suppressed, &size); err != nil || !suppressed || size != 0 {
		t.Fatal(suppressed, size, err)
	}
	if _, err = s.GetSnapshot(ctx, d.Snapshot.ID); err != nil {
		t.Fatal("historical snapshot lost", err)
	}
	late := notes.NewSnapshot(p)
	if err = s.SaveNoteSnapshot(ctx, "", late, p); err != nil {
		t.Fatal(err)
	}
	page, err := s.ListNotes(ctx, notes.ListInput{Limit: 50})
	if err != nil || page.Total != 0 {
		t.Fatal("late request restored removed note", page, err)
	}
	p.StartedAtMS = time.Now().Add(time.Second).UnixMilli()
	fresh := notes.NewSnapshot(p)
	if err = s.SaveNoteSnapshot(ctx, "", fresh, p); err != nil {
		t.Fatal(err)
	}
	page, err = s.ListNotes(ctx, notes.ListInput{Limit: 50})
	if err != nil || page.Total != 1 {
		t.Fatal("explicit parse did not restore note", page, err)
	}
}

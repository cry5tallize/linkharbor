package storage

import (
	"context"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/covers"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/notes"
	"testing"
	"time"
)

func TestRemovedNoteKeepsSnapshotAndRejectsLateCover(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	p := notePayloads(t)[0]
	d := notes.NewSnapshot(p)
	if err := s.SaveNoteSnapshot(ctx, "", d, p); err != nil {
		t.Fatal(err)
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

package storage

import (
	"context"
	"fmt"
	"testing"

	"github.com/cry5tallize/linkharbor/internal/modules/downloads"
	"github.com/cry5tallize/linkharbor/internal/modules/notes"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
)

func TestNotesExcludeDownloadedBeforeCountsAndPagination(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	base := notePayloads(t)[0]
	states := []downloads.State{downloads.Succeeded, downloads.Failed, downloads.Partial, downloads.Running, downloads.Succeeded}
	for i, state := range states {
		payload := base
		payload.Platform = site.XHS
		payload.Note.ID = fmt.Sprintf("%024x", i+1)
		payload.Note.Title = "filter-test"
		detail := notes.NewSnapshot(payload)
		if err := s.SaveNoteSnapshot(ctx, "", detail, payload); err != nil {
			t.Fatal(err)
		}
		id := fmt.Sprintf("download-filter-%d", i)
		plan := downloads.Plan{NoteID: payload.Note.ID, SnapshotID: detail.Snapshot.ID, Title: payload.Note.Title, Config: downloads.Defaults(t.TempDir()), RelativeDirectory: id, Hash: id, Items: []downloads.PlannedItem{{Sequence: 1, Kind: downloads.MediaText}}}
		if err := s.CreateDownloadTask(ctx, id, id, plan); err != nil {
			t.Fatal(err)
		}
		platform := payload.Platform
		// A successful download on a different platform must not hide this note.
		if i == 4 {
			platform = site.Douyin
			if platform == payload.Platform {
				platform = site.Kuaishou
			}
		}
		if _, err := s.writer.ExecContext(ctx, "UPDATE download_tasks SET state=?,platform=? WHERE id=?", state, platform, id); err != nil {
			t.Fatal(err)
		}
	}
	input := notes.ListInput{Limit: 1, ExcludeDownloaded: true}
	seen := map[string]bool{}
	for {
		page, err := s.ListNotes(ctx, input)
		if err != nil {
			t.Fatal(err)
		}
		if page.Total != 4 || page.Facets.All != 4 {
			t.Fatalf("counts include completed downloads: %+v", page)
		}
		for _, note := range page.Items {
			if seen[note.ID] || note.ID == fmt.Sprintf("%024x", 1) {
				t.Fatalf("unexpected note %s", note.ID)
			}
			seen[note.ID] = true
		}
		if !page.HasMore {
			break
		}
		input.BeforeID, input.BeforeAtMS = page.NextID, page.NextAtMS
	}
	if len(seen) != 4 {
		t.Fatalf("filtered pagination lost notes: %v", seen)
	}
	page, err := s.ListNotes(ctx, notes.ListInput{Limit: 50})
	if err != nil || page.Total != 5 || len(page.Items) != 5 {
		t.Fatalf("unfiltered contract changed: %+v, %v", page, err)
	}
}

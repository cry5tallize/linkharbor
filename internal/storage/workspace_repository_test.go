package storage

import (
	"context"
	"fmt"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/downloads"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/notes"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/workspace"
	"testing"
)

func TestLibraryGlobalFiltersPublishedCursorAndCurrentSummaries(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	base := notePayloads(t)[0]
	for i := 0; i < 105; i++ {
		p := base
		p.Note.ID = fmt.Sprintf("%024x", i+1)
		p.Note.Title = fmt.Sprintf("note-%03d", i)
		p.Note.Type = "normal"
		p.Note.HasLivePhoto = i%2 == 0
		if i == 104 {
			p.Note.Type = "video"
			p.Note.Title = "outside first page"
		}
		if i%3 == 0 {
			p.Note.CreatedAtMS = nil
		} else {
			at := int64(100)
			p.Note.CreatedAtMS = &at
		}
		d := notes.NewSnapshot(p)
		d.Snapshot.FetchedAtMS = 1000
		if err := s.SaveNoteSnapshot(ctx, "", d, p); err != nil {
			t.Fatal(err)
		}
	}
	p, err := s.ListNotes(ctx, notes.ListInput{Limit: 50, Search: "outside", Kind: notes.KindVideo})
	if err != nil || len(p.Items) != 1 || p.Total != 1 || p.Items[0].AuthorAvatar == "" {
		t.Fatal(p, err)
	}
	live, err := s.ListNotes(ctx, notes.ListInput{Limit: 50, LiveFilter: notes.LiveOnly})
	if err != nil || live.Total != 53 || live.Facets.All != 105 || live.Facets.Live != 53 {
		t.Fatal(live, err)
	}
	seen := map[string]bool{}
	input := notes.ListInput{Limit: 7, Sort: notes.SortPublished}
	for {
		page, e := s.ListNotes(ctx, input)
		if e != nil {
			t.Fatal(e)
		}
		for _, n := range page.Items {
			if seen[n.ID] {
				t.Fatal("duplicate published cursor", n.ID)
			}
			seen[n.ID] = true
		}
		if !page.HasMore {
			break
		}
		input.BeforeAtMS, input.BeforeID = page.NextAtMS, page.NextID
	}
	if len(seen) != 105 {
		t.Fatal("lost null/same-time rows", len(seen))
	}
	id := p.Items[0].ID
	changed := base
	changed.Note.ID = id
	changed.Note.Title = "fresh snapshot"
	d := notes.NewSnapshot(changed)
	if err = s.SaveNoteSnapshot(ctx, "", d, changed); err != nil {
		t.Fatal(err)
	}
	resolved, err := s.ResolveNoteSummaries(ctx, []string{id, "missing"})
	if err != nil || len(resolved.Items) != 1 || resolved.Items[0].SnapshotID != d.Snapshot.ID || len(resolved.MissingIDs) != 1 {
		t.Fatal(resolved, err)
	}
}
func TestWorkspaceCountersAndDownloadCompletionPagination(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	p := notePayloads(t)[0]
	d := notes.NewSnapshot(p)
	if err := s.SaveNoteSnapshot(ctx, "", d, p); err != nil {
		t.Fatal(err)
	}
	// A second immutable snapshot is still one local note.
	other := notes.NewSnapshot(p)
	if err := s.SaveNoteSnapshot(ctx, "", other, p); err != nil {
		t.Fatal(err)
	}
	for i, state := range []downloads.State{downloads.Succeeded, downloads.Failed, downloads.Paused, downloads.Running, downloads.Succeeded} {
		id := fmt.Sprint("task", i)
		plan := downloads.Plan{NoteID: p.Note.ID, SnapshotID: d.Snapshot.ID, Title: id, AuthorID: p.Note.User.ID, AuthorName: p.Note.User.Nickname, Config: downloads.Defaults(t.TempDir()), RelativeDirectory: id, Hash: id, Items: []downloads.PlannedItem{{Sequence: 1, Kind: downloads.MediaText}}}
		if err := s.CreateDownloadTask(ctx, id, id, plan); err != nil {
			t.Fatal(err)
		}
		finished := int64(1200 - i*100)
		if _, err := s.writer.ExecContext(ctx, "UPDATE download_tasks SET state=?,started_at_ms=?,finished_at_ms=? WHERE id=?", state, 100+i*10, finished, id); err != nil {
			t.Fatal(err)
		}
		if _, err := s.writer.ExecContext(ctx, "INSERT INTO download_history(task_id,started_at_ms) VALUES(?,?)", id, 100+i*10); err != nil {
			t.Fatal(err)
		}
	}
	result, err := s.WorkspaceSnapshot(ctx, workspace.Input{DayStartMS: 1000, DayEndMS: 1300})
	if err != nil || result.Counts.NoteTotal != 1 || result.Counts.DownloadActive != 1 || result.Counts.DownloadAttention != 1 || result.Counts.DownloadTodaySucceeded != 1 || len(result.RecentNotes) != 1 || len(result.RecentCompleted) != 2 {
		t.Fatal(result, err)
	}
	first, err := s.ListDownloadTasks(ctx, downloads.ListInput{Limit: 1}, true)
	if err != nil || first.Items[0].ID != "task0" || first.NextAtMS != 1200 {
		t.Fatal(first, err)
	}
	next, err := s.ListDownloadTasks(ctx, downloads.ListInput{Limit: 1, BeforeAtMS: first.NextAtMS, BeforeID: first.NextID}, true)
	if err != nil || next.Items[0].ID != "task1" {
		t.Fatal(next, err)
	}
	filtered, err := s.ListDownloadTasks(ctx, downloads.ListInput{Limit: 50, State: downloads.Succeeded, SinceMS: 1000, UntilMS: 1300}, true)
	if err != nil || filtered.Total != 1 || len(filtered.Items) != 1 {
		t.Fatal(filtered, err)
	}
	pending, err := s.ListDownloadTasks(ctx, downloads.ListInput{Limit: 50, Group: downloads.GroupPending}, false)
	if err != nil || pending.Total != 3 || pending.Facets.All != 5 || pending.Facets.Attention != 1 {
		t.Fatal(pending, err)
	}
}

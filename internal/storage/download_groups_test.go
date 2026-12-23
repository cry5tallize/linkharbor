package storage

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"testing"

	"github.com/cry5tallize/linkharbor/internal/modules/downloads"
	"github.com/cry5tallize/linkharbor/internal/modules/notes"
)

func TestDownloadUnifiedGroupsAndFinishedCursor(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	payload := notePayloads(t)[0]
	snapshot := notes.NewSnapshot(payload)
	if err := s.SaveNoteSnapshot(ctx, "", snapshot, payload); err != nil {
		t.Fatal(err)
	}
	for state := downloads.Queued; state <= downloads.Interrupted; state++ {
		id := fmt.Sprintf("state-%02d", state)
		plan := downloads.Plan{NoteID: payload.Note.ID, SnapshotID: snapshot.Snapshot.ID, Title: "unified " + id, Config: downloads.Defaults(t.TempDir()), RelativeDirectory: id, Hash: id, Items: []downloads.PlannedItem{{Sequence: 1, Kind: downloads.MediaText}}}
		if err := s.CreateDownloadTask(ctx, id, id, plan); err != nil {
			t.Fatal(err)
		}
		var finished any
		if state >= downloads.Succeeded && state <= downloads.Canceled {
			// Shared completion timestamps exercise the ID tie-breaker.
			finished = int64(1000)
		}
		if _, err := s.writer.ExecContext(ctx, "UPDATE download_tasks SET state=?,created_at_ms=?,started_at_ms=500,finished_at_ms=? WHERE id=?", state, 2000-int(state), finished, id); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		action downloads.BatchAction
		filter downloads.ListInput
		want   []string
	}{
		{downloads.ActionPause, downloads.ListInput{Page: 2, Limit: 1}, []string{"state-01", "state-02", "state-03", "state-05"}},
		{downloads.ActionPause, downloads.ListInput{Group: downloads.GroupWaiting}, []string{"state-01", "state-05"}},
		{downloads.ActionResume, downloads.ListInput{}, []string{"state-04", "state-10"}},
		{downloads.ActionResume, downloads.ListInput{Group: downloads.GroupAttention}, []string{"state-10"}},
		{downloads.ActionRetry, downloads.ListInput{Group: downloads.GroupAttention}, []string{"state-07", "state-08"}},
		{downloads.ActionRetry, downloads.ListInput{Group: downloads.GroupPaused, State: downloads.Failed}, []string{"state-08"}},
		{downloads.ActionDelete, downloads.ListInput{Group: downloads.GroupFinished}, []string{"state-06", "state-09"}},
		{downloads.ActionDelete, downloads.ListInput{Search: "UNIFIED state-09", NoteID: payload.Note.ID, SinceMS: 1000, UntilMS: 1001}, []string{"state-09"}},
		{downloads.ActionDelete, downloads.ListInput{UntilMS: 1000}, nil},
		{downloads.ActionDelete, downloads.ListInput{BatchID: "other"}, nil},
		{downloads.ActionPause, downloads.ListInput{AuthorID: "other"}, nil},
	} {
		got, err := s.DownloadActionTargets(ctx, tc.filter, tc.action)
		if err != nil || !slices.Equal(got, tc.want) {
			t.Fatalf("targets %+v: got %v, err=%v", tc, got, err)
		}
	}
	if total, err := s.CountActiveDownloads(ctx); err != nil || total != 4 {
		t.Fatal("active badge must exclude paused and interrupted tasks", total, err)
	}
	if seed, err := s.DownloadMetricSeed(ctx, 2); err != nil || len(seed) != 2 {
		t.Fatal("bounded metric seed", seed, err)
	}
	// All states are represented once. Compare smart page boundaries against
	// the chronological SQL filter, including the legacy overlapping groups.
	for group := downloads.GroupAll; group <= downloads.GroupEnded; group++ {
		input := downloads.ListInput{Group: group, Search: "UNIFIED", Sort: "newest", Page: 1, Limit: 20}
		full, err := s.ListDownloadTasks(ctx, input, false)
		if err != nil || full.Total != int64(len(full.Items)) {
			t.Fatalf("group %d: count disagrees with SQL: %d vs %d, %v", group, full.Total, len(full.Items), err)
		}
		remaining := make(map[string]bool)
		for _, task := range full.Items {
			remaining[task.ID] = true
		}
		input.Sort, input.Limit = "smart", 2
		for len(remaining) > 0 {
			page, err := s.ListDownloadTasks(ctx, input, false)
			if err != nil || len(page.Items) != min(2, len(remaining)) || page.Facets != full.Facets || page.Total != full.Total {
				t.Fatalf("group %d page %d: unexpected smart page: %+v, %v", group, input.Page, page, err)
			}
			summary, err := s.ListDownloadSummaries(ctx, input)
			if err != nil || summary.Total != page.Total || summary.Facets != page.Facets || summary.HasMore != page.HasMore || len(summary.Items) != len(page.Items) {
				t.Fatalf("summary pagination differs: %+v %v", summary, err)
			}
			for i, row := range summary.Items {
				task := page.Items[i]
				if row.ID != task.ID || row.State != task.State || row.QueuePosition != task.QueuePosition || row.Title != task.Title || row.SnapshotID != task.SnapshotID || row.Preview == nil {
					t.Fatalf("summary row differs: %+v vs %+v", row, task)
				}
			}
			for _, task := range page.Items {
				if !remaining[task.ID] {
					t.Fatalf("group %d: unexpected or repeated %s", group, task.ID)
				}
				delete(remaining, task.ID)
			}
			if page.HasMore != (len(remaining) > 0) || (page.HasMore && page.NextID != page.Items[len(page.Items)-1].ID) {
				t.Fatalf("group %d page %d: invalid pagination", group, input.Page)
			}
			input.Page++
		}
	}
	for _, tc := range []struct {
		sort  string
		group downloads.ListGroup
		page  int
		total int64
		first string
	}{
		{"smart", 0, 1, 10, "state-03"},
		{"smart", 0, 2, 10, "state-05"},
		{"smart", downloads.GroupTransferring, 1, 2, "state-03"},
		{"smart", downloads.GroupWaiting, 1, 2, "state-05"},
		{"smart", downloads.GroupAttention, 1, 3, ""},
		{"smart", downloads.GroupEnded, 1, 2, "state-06"},
		{"oldest", 0, 1, 10, "state-10"},
		{"newest", 0, 1, 10, "state-01"},
	} {
		p, err := s.ListDownloadTasks(ctx, downloads.ListInput{Limit: 2, Page: tc.page, Sort: tc.sort, Group: tc.group}, false)
		if err != nil || p.Total != tc.total || len(p.Items) != 2 || (tc.first != "" && p.Items[0].ID != tc.first) || p.Facets.Transferring != 2 || p.Facets.Waiting != 2 || p.Facets.Ended != 2 {
			t.Fatalf("%+v: total=%d facets=%+v err=%v", tc, p.Total, p.Facets, err)
		}
	}
	ongoing, err := s.ListDownloadTasks(ctx, downloads.ListInput{Limit: 50, Group: downloads.GroupOngoing}, false)
	if err != nil || ongoing.Total != 6 || len(ongoing.Items) != 6 || ongoing.Facets.Finished != 4 || ongoing.Facets.Ongoing != 6 {
		t.Fatal(ongoing, err)
	}
	for _, task := range ongoing.Items {
		if task.State >= downloads.Succeeded && task.State <= downloads.Canceled {
			t.Fatal("finished task in ongoing group", task)
		}
	}
	finishedPage, err := s.ListDownloadTasks(ctx, downloads.ListInput{Limit: 2, Page: 2, Group: downloads.GroupFinished, Search: "unified"}, false)
	if err != nil || finishedPage.Total != 4 || len(finishedPage.Items) != 2 || finishedPage.Items[0].ID != "state-07" || finishedPage.Items[1].ID != "state-06" || finishedPage.HasMore {
		t.Fatal("direct page must preserve finished ordering and filters", finishedPage, err)
	}
	lastPage, err := s.ListDownloadTasks(ctx, downloads.ListInput{Limit: 3, Page: 4}, false)
	if err != nil || lastPage.Total != 10 || len(lastPage.Items) != 1 || lastPage.Items[0].ID != "state-10" || lastPage.HasMore {
		t.Fatal("partial final page", lastPage, err)
	}
	oversizedPage, err := s.ListDownloadTasks(ctx, downloads.ListInput{Limit: 20, Page: 2, Group: downloads.GroupOngoing}, false)
	if err != nil || len(oversizedPage.Items) != 0 || oversizedPage.Total != 6 || oversizedPage.Facets.Finished != 4 {
		t.Fatal("out of range pages must still return current counts", oversizedPage, err)
	}
	seen := map[string]bool{}
	input := downloads.ListInput{Limit: 1, Group: downloads.GroupFinished, Search: "unified"}
	for {
		page, err := s.ListDownloadTasks(ctx, input, false)
		if err != nil || page.Total != 4 || page.Facets.All != 10 || len(page.Items) != 1 {
			t.Fatal(page, err)
		}
		task := page.Items[0]
		if seen[task.ID] || task.State < downloads.Succeeded || task.State > downloads.Canceled || task.HistoryAtMS != 1000 {
			t.Fatal("incorrect finished cursor membership", task)
		}
		seen[task.ID] = true
		if !page.HasMore {
			break
		}
		if page.NextAtMS != 1000 {
			t.Fatal("cursor uses creation time instead of completion time", page)
		}
		input.BeforeAtMS, input.BeforeID = page.NextAtMS, page.NextID
	}
	if len(seen) != 4 {
		t.Fatal(seen)
	}
	filtered, err := s.ListDownloadTasks(ctx, downloads.ListInput{Limit: 50, Group: downloads.GroupFinished, SinceMS: 1000, UntilMS: 1001}, false)
	if err != nil || filtered.Total != 4 {
		t.Fatal(filtered, err)
	}
	if _, err := s.writer.ExecContext(ctx, "UPDATE download_tasks SET state=? WHERE id='state-08'", downloads.Queued); err != nil {
		t.Fatal(err)
	}
	retried, err := s.ListDownloadTasks(ctx, downloads.ListInput{Limit: 50, Group: downloads.GroupFinished}, false)
	if err != nil || retried.Total != 3 || retried.Facets.Ongoing != 7 {
		t.Fatal(retried, err)
	}
}

func TestDownloadSmartOrderBeforePagination(t *testing.T) {
	s := openTestStore(t)
	ctx := context.Background()
	payload := notePayloads(t)[0]
	snapshot := notes.NewSnapshot(payload)
	if err := s.SaveNoteSnapshot(ctx, "", snapshot, payload); err != nil {
		t.Fatal(err)
	}
	plan := downloads.Plan{
		NoteID: payload.Note.ID, SnapshotID: snapshot.Snapshot.ID, Config: downloads.Defaults(t.TempDir()),
		Items: []downloads.PlannedItem{{Sequence: 1, Kind: downloads.MediaText}},
	}
	for i := 0; i < 200; i++ {
		id := fmt.Sprintf("task-%03d", i)
		plan.Title, plan.RelativeDirectory, plan.Hash = id, id, id
		if err := s.CreateDownloadTask(ctx, id, id, plan); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.writer.ExecContext(ctx, "UPDATE download_tasks SET state=?, created_at_ms=1 WHERE id='task-199'", downloads.Running); err != nil {
		t.Fatal(err)
	}
	for page := 1; page <= 10; page++ {
		p, err := s.ListDownloadTasks(ctx, downloads.ListInput{Limit: 20, Page: page, Sort: "smart"}, false)
		if err != nil || p.Total != 200 || len(p.Items) != 20 {
			t.Fatalf("page %d: total=%d err=%v", page, p.Total, err)
		}
		for i, task := range p.Items {
			want := fmt.Sprintf("task-%03d", ((page-1)*20+i+199)%200)
			if task.ID != want {
				t.Fatalf("page %d row %d: got %s, want %s", page, i, task.ID, want)
			}
			if task.QueuePosition != (page-1)*20+i {
				t.Fatalf("%s: unexpected queue position %d", task.ID, task.QueuePosition)
			}
		}
	}
	for _, order := range []string{"oldest", "newest", "smart"} {
		input := downloads.ListInput{Page: 1, Limit: 20, Sort: order}
		full, err := s.ListDownloadTasks(ctx, input, false)
		if err != nil {
			t.Fatal(err)
		}
		summary, err := s.ListDownloadSummaries(ctx, input)
		if err != nil || len(summary.Items) != 20 {
			t.Fatal(err, len(summary.Items))
		}
		for i, task := range full.Items {
			if summary.Items[i].ID != task.ID || summary.Items[i].QueuePosition != task.QueuePosition {
				t.Fatalf("%s summary mismatch at %d", order, i)
			}
		}
		if order == "smart" {
			before, err := json.Marshal(full)
			if err != nil {
				t.Fatal(err)
			}
			after, err := json.Marshal(summary)
			if err != nil || len(after) >= len(before) {
				t.Fatalf("summary payload: %d vs %d: %v", len(after), len(before), err)
			}
			t.Logf("20 tasks: full=%d B, summary=%d B", len(before), len(after))
		}
	}
	filter := downloads.ListInput{Limit: 20, Page: 1, Search: "task-198", Sort: "newest"}
	p, err := s.ListDownloadTasks(ctx, filter, false)
	if err != nil || len(p.Items) != 1 || p.Items[0].QueuePosition != 199 {
		t.Fatal("search must preserve global position", p, err)
	}
	if _, err := s.writer.ExecContext(ctx, "INSERT INTO note_claims(note_id,task_id,acquired_at_ms) VALUES (?,'task-199',1)", payload.Note.ID); err != nil {
		t.Fatal(err)
	}
	p, err = s.ListDownloadTasks(ctx, filter, false)
	if err != nil || len(p.Items) != 1 || p.Items[0].QueuePosition != -1 {
		t.Fatal("claimed notes are not ready", p, err)
	}
}

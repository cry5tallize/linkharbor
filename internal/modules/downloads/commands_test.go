package downloads

import (
	"context"
	"errors"
	"slices"
	"testing"
)

type commandRepository struct {
	Repository
	calls int
	tasks map[string]Task
}

func (r *commandRepository) GetDownloadTask(_ context.Context, id string) (Task, error) {
	t, ok := r.tasks[id]
	if !ok {
		return Task{}, ErrNotFound
	}
	return t, nil
}
func (r *commandRepository) StopDownloadTask(_ context.Context, id string, state State) error {
	r.calls++
	t := r.tasks[id]
	t.State = state
	r.tasks[id] = t
	return nil
}
func TestBatchCommandsAreBoundedPartialAndIdempotent(t *testing.T) {
	r := &commandRepository{tasks: map[string]Task{"a": {ID: "a", State: Queued}, "b": {ID: "b", State: Succeeded}}}
	s := &Service{repository: r, active: map[string]*activeTask{}, hub: NewHub(context.Background(), nil), wake: make(chan struct{}, 1)}
	defer s.hub.Close()
	input := BatchCommand{RequestID: "batch", Action: ActionPause, TaskIDs: []string{"a", "b", "missing", "a"}}
	out, err := s.ApplyBatch(context.Background(), input)
	if err != nil || len(out.Items) != 3 || out.Items[0].State != Paused || out.Items[1].Error == "" || out.Items[2].Error == "" || r.calls != 1 {
		t.Fatal(out, err, r.calls)
	}
	out, err = s.ApplyBatch(context.Background(), input)
	if err != nil || r.calls != 1 {
		t.Fatal("duplicate command executed", out, err)
	}
	input.Action = ActionResume
	if _, err = s.ApplyBatch(context.Background(), input); !errors.Is(err, ErrConflict) {
		t.Fatal("changed fingerprint accepted", err)
	}
	if _, err = s.ApplyBatch(context.Background(), BatchCommand{RequestID: "large", Action: ActionPause, TaskIDs: make([]string, 201)}); err == nil {
		t.Fatal("unbounded command accepted")
	}
}

type removalRepository struct{ *commandRepository }

type batchRemovalRepository struct {
	*commandRepository
	ids []string
}

func (r *batchRemovalRepository) RemoveDownloadRecords(_ context.Context, ids []string) ([]CommandResult, error) {
	r.calls++
	r.ids = slices.Clone(ids)
	results := make([]CommandResult, len(ids))
	for i, id := range ids {
		results[i] = CommandResult{ID: id, State: Succeeded}
	}
	return results, nil
}

func TestBatchRemovalEmitsOneReplayableDelta(t *testing.T) {
	ctx := context.Background()
	r := &batchRemovalRepository{commandRepository: &commandRepository{}}
	h := &Hub{run: "run", pending: map[string]TaskProgress{}, metrics: newMetricSampler()}
	s := &Service{ctx: ctx, repository: r, active: map[string]*activeTask{"active": {}}, hub: h}
	cmd := BatchCommand{RequestID: "remove", Action: ActionDelete, TaskIDs: []string{"a", "active", "b", "a"}}
	for i := 0; i < 2; i++ {
		out, err := s.ApplyBatch(ctx, cmd)
		if err != nil || len(out.Items) != 3 || out.Items[1].Error == "" || r.calls != 1 || !slices.Equal(r.ids, []string{"a", "b"}) {
			t.Fatal(out, err, r.calls, r.ids)
		}
		h.flush()
	}
	replay := h.Since(ChangesInput{RunID: "run"})
	if replay.NeedsResync || len(replay.Batches) != 1 || !slices.Equal(replay.Batches[0].Removed, r.ids) {
		t.Fatal(replay)
	}
}

func (r *removalRepository) RemoveDownloadRecord(_ context.Context, id string, _ string, _ func(Task, Item, bool) (bool, error)) (RemovalCounts, error) {
	t, ok := r.tasks[id]
	if !ok {
		return RemovalCounts{}, nil
	}
	if t.State < Succeeded || t.State > Canceled {
		return RemovalCounts{}, ErrBusy
	}
	r.calls++
	delete(r.tasks, id)
	return RemovalCounts{State: t.State}, nil
}
func TestBatchDeletionKeepsRunningTasksAndIsIdempotent(t *testing.T) {
	ctx := context.Background()
	r := &removalRepository{&commandRepository{tasks: map[string]Task{"done": {ID: "done", State: Succeeded}, "running": {ID: "running", State: Running}}}}
	s := &Service{ctx: ctx, repository: r, active: map[string]*activeTask{}, hub: NewHub(ctx, nil)}
	defer s.hub.Close()
	input := BatchCommand{RequestID: "delete", Action: ActionDelete, TaskIDs: []string{"done", "running"}}
	result, err := s.ApplyBatch(ctx, input)
	if err != nil || len(result.Items) != 2 || result.Items[0].Error != "" || result.Items[1].Error == "" || r.calls != 1 {
		t.Fatal(result, err, r.calls)
	}
	if _, err = s.ApplyBatch(ctx, input); err != nil || r.calls != 1 {
		t.Fatal("delete retried", err, r.calls)
	}
	input.DeleteFiles = true
	if _, err = s.ApplyBatch(ctx, input); !errors.Is(err, ErrConflict) {
		t.Fatal("file deletion flag omitted from fingerprint", err)
	}
}

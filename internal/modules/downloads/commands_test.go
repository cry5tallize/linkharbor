package downloads

import (
	"context"
	"errors"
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

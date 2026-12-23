package downloads

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func TestCompactReplayKeepsBoundariesAndRing(t *testing.T) {
	h := &Hub{run: "test", metrics: newMetricSampler(), pending: map[string]TaskProgress{}}
	for i := 1; i <= 64; i++ {
		total := int64(100)
		task := Task{ID: "a", State: Running, CurrentTotal: &total, CurrentBytes: int64(i), UpdatedAtMS: int64(i)}
		switch i {
		case 20:
			task.State = Paused
		case 40:
			task.SuccessfulItems = 1
		}
		h.Publish(task, false)
		if i == 50 {
			h.RemoveMany([]string{"b"})
		}
		h.flush()
	}
	out := h.Since(ChangesInput{RunID: h.run})
	if out.NeedsResync || len(out.Batches) != 64 || len(out.Batches[49].Removed) != 1 {
		t.Fatal("lost replay or deletion")
	}
	var kept []int64
	for i, batch := range out.Batches {
		if batch.Sequence != int64(i+1) || len(h.ring[i].Changes) != 1 {
			t.Fatal("broken sequence or mutated ring", i)
		}
		for _, task := range batch.Changes {
			kept = append(kept, task.CurrentBytes)
		}
	}
	if fmt.Sprint(kept) != "[19 20 39 40 64]" {
		t.Fatal(kept)
	}
	before, _ := json.Marshal(h.ring)
	after, _ := json.Marshal(out.Batches)
	t.Logf("64 replay batches: %d -> %d bytes", len(before), len(after))
}

func TestReplayBudgetResyncWithoutPartialResults(t *testing.T) {
	h := &Hub{run: "test", metrics: newMetricSampler(), pending: map[string]TaskProgress{}}
	for i := 0; i < 8; i++ {
		for j := 0; j < 200; j++ {
			h.Publish(Task{ID: fmt.Sprint(j), State: Failed, Revision: int64(i), Failure: &Failure{Message: strings.Repeat("错", 80)}}, false)
		}
		h.flush()
	}
	out := h.Since(ChangesInput{RunID: h.run})
	if !out.NeedsResync || len(out.Batches) != 0 || out.Sequence != 8 {
		t.Fatal("oversized replay returned partial events")
	}
	tail := h.Since(ChangesInput{RunID: h.run, Sequence: 7})
	body, err := json.Marshal(tail)
	if err != nil || tail.NeedsResync || len(tail.Batches) != 1 || len(body) > replayBudget {
		t.Fatal("short replay corrupted", err)
	}
}

func TestTransferSnapshotExcludesDormantQueue(t *testing.T) {
	h := &Hub{run: "test", sequence: 7, metrics: newMetricSampler()}
	s := &Service{hub: h, active: map[string]*activeTask{"a": {task: Task{ID: "a", State: Running, CurrentBytes: 99}}}}
	seed := make([]TaskProgress, metricsTaskLimit+1)
	for i := range seed {
		seed[i] = TaskProgress{ID: fmt.Sprint(i), State: Queued}
	}
	h.Seed(seed)
	got := s.Transfers()
	if got.Sequence != 7 || len(got.Tasks) != 1 || got.Tasks[0].CurrentBytes != 99 || !got.Metrics.Limited {
		t.Fatal("worker snapshot lost live progress")
	}
}

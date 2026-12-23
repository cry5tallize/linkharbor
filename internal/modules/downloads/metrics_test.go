package downloads

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

func metricTaskFixture(id string, bytes int64) TaskProgress {
	return TaskProgress{ID: id, State: Running, TransferredBytes: bytes, Revision: 1, UpdatedAtMS: bytes}
}
func TestBackendMetricsRatesExpiryAndWindow(t *testing.T) {
	start := time.Unix(1000, 0)
	m := newMetricSampler()
	m.update(metricTaskFixture("a", 5000), start)
	m.update(metricTaskFixture("b", 8000), start)
	m.sample(start)
	m.update(metricTaskFixture("a", 6000), start.Add(time.Second))
	m.update(metricTaskFixture("b", 10000), start.Add(time.Second))
	out := m.sample(start.Add(time.Second))
	if out.Speed != 3000 || out.Transferred != 3000 || out.Running != 2 {
		t.Fatal(out)
	}
	if stale := m.sample(start.Add(5 * time.Second)); stale.Speed != 0 || len(stale.Rates) != 0 {
		t.Fatal("stale rate retained", stale)
	}
	for second := 6; second <= 120; second++ {
		now := start.Add(time.Duration(second) * time.Second)
		m.update(metricTaskFixture("a", int64(second)*1000), now)
		out = m.sample(now)
		if len(out.History) > 60 {
			t.Fatal("history count unbounded")
		}
		for _, point := range out.History {
			if out.SampledAtMS-point.AtMS >= 60000 {
				t.Fatal("expired point retained")
			}
		}
	}
	m.update(TaskProgress{ID: "a", State: Paused, Revision: 2, TransferredBytes: 120000}, start.Add(121*time.Second))
	m.update(TaskProgress{ID: "b", State: Succeeded, Revision: 2, TransferredBytes: 10000}, start.Add(121*time.Second))
	idle := m.sample(start.Add(181 * time.Second))
	if idle.Speed != 0 || len(idle.History) != 0 || len(m.tasks["a"].points) != 0 || idle.Paused != 1 {
		t.Fatal("idle resources retained", idle)
	}
	copy := m.snapshot()
	copy.Rates = append(copy.Rates, TaskRate{ID: "altered"})
	if len(m.snapshot().Rates) != 0 {
		t.Fatal("snapshot aliased")
	}
}
func TestBackendMetricsHardBoundsAndHubClose(t *testing.T) {
	now := time.Now()
	m := newMetricSampler()
	for n := 0; n < metricsTaskLimit+2; n++ {
		m.update(metricTaskFixture(fmt.Sprint(n), 0), now)
	}
	if len(m.tasks) != metricsTaskLimit || !m.sample(now).Limited {
		t.Fatal("task capacity unbounded")
	}
	m = newMetricSampler()
	for n := 0; n < 100; n++ {
		m.update(metricTaskFixture("fast", int64(n)), now.Add(time.Duration(n)*time.Millisecond))
	}
	if len(m.tasks["fast"].points) > ratePointLimit {
		t.Fatal("rate samples unbounded")
	}
	h := NewHub(context.Background(), nil)
	h.Seed([]TaskProgress{metricTaskFixture("task", 0)})
	h.Close()
	h.Publish(Task{ID: "late", State: Running, TransferredBytes: 100, Revision: 1, UpdatedAtMS: 100}, true)
	if len(h.metrics.tasks) != 0 || len(h.ring) != 0 || len(h.pending) != 0 {
		t.Fatal("closed hub retained data")
	}
	select {
	case <-h.done:
	default:
		t.Fatal("sampler goroutine still running")
	}
}
func TestDownloadProgressReplayPayload(t *testing.T) {
	var emitted EventBatch
	h := &Hub{run: "run", pending: map[string]TaskProgress{}, metrics: newMetricSampler(), emit: func(b EventBatch) { emitted = b }}
	task := Task{ID: "sample", Title: "static title", Config: Defaults("downloads"), State: Running, PlannedItems: 10, CurrentBytes: 4096, Revision: 3}
	h.Publish(task, false)
	h.flush()
	replay := h.Since(ChangesInput{RunID: "run"})
	if emitted.SchemaVersion != 2 || len(emitted.Changes) != 1 || len(replay.Batches) != 1 || replay.Batches[0].Changes[0] != task.progress() {
		t.Fatal("missing progress in event or replay", emitted, replay)
	}
	before, err := json.Marshal(task)
	if err != nil {
		t.Fatal(err)
	}
	after, err := json.Marshal(emitted.Changes[0])
	if err != nil || strings.Contains(string(after), "config") || strings.Contains(string(after), "title") || len(after) >= len(before) {
		t.Fatalf("unexpected progress payload: %s %v", after, err)
	}
	t.Logf("one task: full=%d B, progress=%d B", len(before), len(after))
}

func TestMetricsEventDoesNotRetainHistoryInReplay(t *testing.T) {
	var emitted EventBatch
	h := &Hub{run: "run", pending: map[string]TaskProgress{}, metrics: newMetricSampler(), emit: func(b EventBatch) { emitted = b }}
	h.metrics.update(metricTaskFixture("a", 0), time.Now())
	h.metrics.sample(time.Now())
	h.metricsDirty = true
	h.flush()
	if emitted.Metrics == nil || len(emitted.Metrics.History) != 1 {
		t.Fatal("metrics event missing")
	}
	if len(h.ring) != 1 || h.ring[0].Metrics != nil {
		t.Fatal("replay retained sampled history")
	}
}

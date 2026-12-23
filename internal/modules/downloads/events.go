package downloads

import (
	"context"
	"crypto/rand"
	"sort"
	"sync"
	"time"
)

const EventName = "downloads:changed"

type EventBatch struct {
	Metrics       *Metrics       `json:"metrics,omitempty"`
	SchemaVersion int            `json:"schema_version"`
	RunID         string         `json:"run_id"`
	Sequence      int64          `json:"sequence"`
	EmittedAtMS   int64          `json:"emitted_at_ms"`
	NeedsResync   bool           `json:"needs_resync"`
	Changes       []TaskProgress `json:"changes"`
	Removed       []string       `json:"removed,omitempty"`
}
type ActiveSnapshot struct {
	Metrics  *Metrics       `json:"metrics,omitempty"`
	RunID    string         `json:"run_id"`
	Sequence int64          `json:"sequence"`
	Tasks    []TaskProgress `json:"tasks"`
}
type ChangesInput struct {
	RunID    string `json:"run_id"`
	Sequence int64  `json:"sequence"`
}
type Changes struct {
	Metrics     *Metrics     `json:"metrics,omitempty"`
	RunID       string       `json:"run_id"`
	Sequence    int64        `json:"sequence"`
	NeedsResync bool         `json:"needs_resync"`
	Batches     []EventBatch `json:"batches"`
}

// Hub coalesces byte updates and bounds both pending changes and its replay ring.
// The emitter runs on the hub goroutine, never on a download worker.
type Hub struct {
	mu           sync.Mutex
	ctx          context.Context
	cancel       context.CancelFunc
	done         chan struct{}
	wake         chan struct{}
	run          string
	sequence     int64
	pending      map[string]TaskProgress
	removed      []string
	ring         []EventBatch
	overflow     bool
	emit         func(EventBatch)
	once         sync.Once
	metrics      *metricSampler
	metricsDirty bool
	closed       bool
}

func NewHub(parent context.Context, emit func(EventBatch)) *Hub {
	ctx, cancel := context.WithCancel(parent)
	h := &Hub{ctx: ctx, cancel: cancel, done: make(chan struct{}), wake: make(chan struct{}, 1), run: rand.Text(), pending: map[string]TaskProgress{}, emit: emit, metrics: newMetricSampler()}
	go h.loop()
	return h
}
func (h *Hub) Publish(t Task, immediate bool) {
	h.mu.Lock()
	if h.closed {
		h.mu.Unlock()
		return
	}
	progress := t.progress()
	h.metrics.update(progress, time.Now())
	if len(h.pending) >= 256 {
		if _, exists := h.pending[t.ID]; !exists {
			h.overflow = true
			h.mu.Unlock()
			if immediate {
				select {
				case h.wake <- struct{}{}:
				default:
				}
			}
			return
		}
	}
	old, exists := h.pending[t.ID]
	if !exists || old.Revision <= t.Revision {
		h.pending[t.ID] = progress
	}
	h.mu.Unlock()
	if immediate {
		select {
		case h.wake <- struct{}{}:
		default:
		}
	}
}
func (h *Hub) RemoveMany(ids []string) {
	h.mu.Lock()
	if h.closed || len(ids) == 0 {
		h.mu.Unlock()
		return
	}
	for _, id := range ids {
		delete(h.metrics.tasks, id)
		delete(h.pending, id)
	}
	if len(h.removed)+len(ids) > 256 {
		h.overflow = true
	} else {
		h.removed = append(h.removed, ids...)
	}
	h.metrics.sample(time.Now())
	h.metricsDirty = true
	h.mu.Unlock()
	select {
	case h.wake <- struct{}{}:
	default:
	}
}
func (h *Hub) loop() {
	defer close(h.done)
	ticker := time.NewTicker(200 * time.Millisecond)
	sampler := time.NewTicker(time.Second)
	defer ticker.Stop()
	defer sampler.Stop()
	for {
		select {
		case <-h.ctx.Done():
			return
		case <-h.wake:
			h.flush()
		case <-ticker.C:
			h.flush()
		case now := <-sampler.C:
			h.mu.Lock()
			previous := h.metrics.current
			current := h.metrics.sample(now)
			h.metricsDirty = current.Running > 0 || len(previous.History) != len(current.History) || previous.Running != current.Running || previous.Queued != current.Queued || previous.Paused != current.Paused || previous.Transferred != current.Transferred
			h.mu.Unlock()
			h.flush()
		}
	}
}
func (h *Hub) flush() {
	h.mu.Lock()
	if len(h.pending) == 0 && len(h.removed) == 0 && !h.overflow && !h.metricsDirty {
		h.mu.Unlock()
		return
	}
	h.sequence++
	b := EventBatch{SchemaVersion: 2, RunID: h.run, Sequence: h.sequence, EmittedAtMS: time.Now().UnixMilli(), NeedsResync: h.overflow, Changes: make([]TaskProgress, 0, len(h.pending))}
	b.Removed, h.removed = h.removed, nil
	if h.metricsDirty {
		current := h.metrics.snapshot()
		b.Metrics = &current
		h.metricsDirty = false
	}
	for _, t := range h.pending {
		b.Changes = append(b.Changes, t)
	}
	sort.Slice(b.Changes, func(i, j int) bool { return b.Changes[i].ID < b.Changes[j].ID })
	clear(h.pending)
	h.overflow = false
	replay := b
	replay.Metrics = nil
	h.ring = append(h.ring, replay)
	if len(h.ring) > 64 {
		copy(h.ring, h.ring[len(h.ring)-64:])
		h.ring = h.ring[:64]
	}
	h.mu.Unlock()
	if h.emit != nil {
		h.emit(b)
	}
}
func (h *Hub) Checkpoint() (string, int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.run, h.sequence
}
func (h *Hub) Since(input ChangesInput) Changes {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := Changes{RunID: h.run, Sequence: h.sequence, Batches: []EventBatch{}}
	current := h.metrics.snapshot()
	out.Metrics = &current
	if input.RunID != h.run || input.Sequence < 0 || input.Sequence > h.sequence || (len(h.ring) > 0 && input.Sequence < h.ring[0].Sequence-1) {
		out.NeedsResync = true
		return out
	}
	for _, b := range h.ring {
		if b.Sequence > input.Sequence {
			out.Batches = append(out.Batches, b)
			if b.NeedsResync {
				out.NeedsResync = true
			}
		}
	}
	return out
}
func (h *Hub) Seed(tasks []TaskProgress) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.closed {
		return
	}
	now := time.Now()
	for _, task := range tasks {
		h.metrics.update(task, now)
	}
	h.metrics.sample(now)
}
func (h *Hub) Metrics() Metrics { h.mu.Lock(); defer h.mu.Unlock(); return h.metrics.snapshot() }
func (h *Hub) Close() {
	h.once.Do(func() {
		h.cancel()
		<-h.done
		h.mu.Lock()
		defer h.mu.Unlock()
		h.closed = true
		h.pending = nil
		h.removed = nil
		h.ring = nil
		h.metrics = newMetricSampler()
		h.metricsDirty = false
		h.emit = nil
	})
}

package downloads

import (
	"math"
	"slices"
	"time"
)

const metricsWindow = 60 * time.Second
const rateWindow = 3 * time.Second
const metricsTaskLimit = 4096
const ratePointLimit = 32

type SpeedSample struct {
	AtMS  int64   `json:"at_ms"`
	Speed float64 `json:"speed"`
}
type TaskRate struct {
	ID    string  `json:"id"`
	Speed float64 `json:"speed"`
}
type Metrics struct {
	Revision    int64         `json:"revision"`
	SampledAtMS int64         `json:"sampled_at_ms"`
	ExpiresAtMS int64         `json:"expires_at_ms"`
	WindowMS    int64         `json:"window_ms"`
	Speed       float64       `json:"speed"`
	Transferred int64         `json:"transferred"`
	Running     int           `json:"running"`
	Queued      int           `json:"queued"`
	Paused      int           `json:"paused"`
	Limited     bool          `json:"limited"`
	History     []SpeedSample `json:"history"`
	Rates       []TaskRate    `json:"rates"`
}
type ratePoint struct {
	at    time.Time
	bytes int64
}
type metricTask struct {
	state                    State
	revision, updated, bytes int64
	touched                  time.Time
	points                   []ratePoint
}
type metricSampler struct {
	tasks       map[string]metricTask
	history     []SpeedSample
	transferred int64
	revision    int64
	limited     bool
	current     Metrics
	lastSample  time.Time
}

func newMetricSampler() *metricSampler {
	return &metricSampler{tasks: map[string]metricTask{}, current: Metrics{WindowMS: metricsWindow.Milliseconds(), History: []SpeedSample{}, Rates: []TaskRate{}}}
}
func ongoingMetric(state State) bool {
	return state == Queued || state == Resolving || state == Running || state == Paused || state == WaitingRetry || state == Interrupted
}
func (m *metricSampler) update(t TaskProgress, now time.Time) {
	old, known := m.tasks[t.ID]
	if known && (t.Revision < old.revision || (t.Revision == old.revision && (t.UpdatedAtMS < old.updated || t.TransferredBytes < old.bytes))) {
		return
	}
	if known {
		delta := max(int64(0), t.TransferredBytes-old.bytes)
		if delta <= math.MaxInt64-m.transferred {
			m.transferred += delta
		}
	}
	if !ongoingMetric(t.State) {
		delete(m.tasks, t.ID)
		return
	}
	if !known && len(m.tasks) >= metricsTaskLimit {
		m.limited = true
		// Large dormant queues must not prevent a worker from reporting speed.
		if t.State != Running {
			return
		}
		for id, entry := range m.tasks {
			if entry.state != Running {
				delete(m.tasks, id)
				break
			}
		}
		if len(m.tasks) >= metricsTaskLimit {
			return
		}
	}
	entry := metricTask{state: t.State, revision: t.Revision, updated: t.UpdatedAtMS, bytes: t.TransferredBytes, touched: now}
	if t.State == Running {
		if known && old.state == Running && len(old.points) > 0 && now.Sub(old.points[len(old.points)-1].at) < rateWindow {
			entry.points = old.points
		}
		if len(entry.points) == 0 || entry.points[len(entry.points)-1].bytes != t.TransferredBytes {
			entry.points = append(entry.points, ratePoint{now, t.TransferredBytes})
			for len(entry.points) > 1 && now.Sub(entry.points[0].at) > rateWindow {
				entry.points = entry.points[1:]
			}
			if len(entry.points) > ratePointLimit {
				entry.points = slices.Clone(entry.points[len(entry.points)-ratePointLimit:])
			}
		}
	}
	m.tasks[t.ID] = entry
}
func (m *metricSampler) sample(now time.Time) Metrics {
	if !m.lastSample.IsZero() && now.Sub(m.lastSample) > rateWindow {
		for id, t := range m.tasks {
			t.points = nil
			m.tasks[id] = t
		}
	}
	m.lastSample = now
	next := Metrics{Revision: m.revision + 1, SampledAtMS: now.UnixMilli(), ExpiresAtMS: now.Add(rateWindow).UnixMilli(), WindowMS: metricsWindow.Milliseconds(), Transferred: m.transferred, Limited: m.limited, History: []SpeedSample{}, Rates: []TaskRate{}}
	for id, t := range m.tasks {
		switch t.state {
		case Running:
			next.Running++
		case Queued, Resolving, WaitingRetry:
			next.Queued++
		case Paused:
			next.Paused++
		}
		if len(t.points) > 0 && now.Sub(t.points[len(t.points)-1].at) >= rateWindow {
			t.points = nil
		}
		for len(t.points) > 1 && now.Sub(t.points[0].at) > rateWindow {
			t.points = t.points[1:]
		}
		m.tasks[id] = t
		if t.state != Running || len(t.points) < 2 {
			continue
		}
		first, last := t.points[0], t.points[len(t.points)-1]
		seconds := now.Sub(first.at).Seconds()
		if seconds >= 0.2 {
			speed := float64(max(int64(0), last.bytes-first.bytes)) / seconds
			next.Speed += speed
			next.Rates = append(next.Rates, TaskRate{id, speed})
		}
	}
	if next.Running == 0 {
		next.ExpiresAtMS = now.Add(metricsWindow).UnixMilli()
	}
	// Idle samples are not appended. Old points are removed by time as well as count.
	history := []SpeedSample{}
	for _, p := range m.history {
		age := now.UnixMilli() - p.AtMS
		if age >= 0 && age < metricsWindow.Milliseconds() {
			history = append(history, p)
		}
	}
	if next.Running > 0 && (len(history) == 0 || now.UnixMilli()-history[len(history)-1].AtMS >= 1000) {
		history = append(history, SpeedSample{now.UnixMilli(), next.Speed})
	}
	if len(history) > 60 {
		history = history[len(history)-60:]
	}
	m.history = slices.Clone(history)
	next.History = slices.Clone(history)
	slices.SortFunc(next.Rates, func(a, b TaskRate) int {
		if a.ID < b.ID {
			return -1
		}
		if a.ID > b.ID {
			return 1
		}
		return 0
	})
	m.revision = next.Revision
	m.current = next
	return next
}
func (m *metricSampler) snapshot() Metrics {
	out := m.current
	out.History = slices.Clone(out.History)
	out.Rates = slices.Clone(out.Rates)
	return out
}

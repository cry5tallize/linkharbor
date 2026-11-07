package monitoring

import (
	"context"
	"crypto/rand"
	"runtime"
	"sync"
	"time"

	"github.com/cry5tallize/xhs_spider_desktop/internal/cachex"
)

const (
	SampleInterval  = 5 * time.Second
	RawRetention    = 2 * time.Hour
	MinuteRetention = 24 * time.Hour
	historyCapacity = 1441
)

type record struct {
	snapshot      Snapshot
	trend         Trend
	gc, scheduler histogram
}

// Service has one writer. Cached records are immutable; only the small active
// minute accumulator is updated. All history indices are bounded scalar values.
type Service struct {
	mu                       sync.RWMutex
	raw                      cachex.Cachex[uint64, record]
	minutes                  cachex.Cachex[uint64, record]
	sequence, minuteSequence uint64
	latest, previous         Snapshot
	active                   record
	activeMinute             int64
	instanceID               string
	reader                   *runtimeReader
	started                  time.Time
	cancel                   context.CancelFunc
	done                     chan struct{}
	once                     sync.Once
}

func newService() *Service {
	return &Service{
		raw:        cachex.New(cachex.HotConfig[uint64, record]{Algorithm: cachex.FIFO, Capacity: historyCapacity, TTL: RawRetention}),
		minutes:    cachex.New(cachex.HotConfig[uint64, record]{Algorithm: cachex.FIFO, Capacity: historyCapacity, TTL: MinuteRetention}),
		instanceID: rand.Text(), reader: newRuntimeReader(), started: time.Now(), done: make(chan struct{}),
	}
}

// Start is called only after application dependencies have initialized. source
// must read in-memory counters only, never perform SQL, disk or network work.
func Start(parent context.Context, source func() (Business, error)) *Service {
	s := newService()
	ctx, cancel := context.WithCancel(parent)
	s.cancel = cancel
	s.collect(source)
	go func() {
		defer close(s.done)
		ticker := time.NewTicker(SampleInterval)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				s.collect(source)
			}
		}
	}()
	return s
}

func (s *Service) collect(source func() (Business, error)) {
	start := time.Now()
	p, gc, sched := s.reader.read()
	b, err := source()
	point := Snapshot{SampledAtMS: start.UnixMilli(), ElapsedMS: start.Sub(s.started).Milliseconds(), Runtime: p, Business: b}
	if err != nil {
		point.BusinessError = err.Error()
	}
	s.mu.RLock()
	prev := s.latest
	s.mu.RUnlock()
	point.MissedSamples = prev.MissedSamples
	if prev.Sequence > 0 {
		dt := point.ElapsedMS - prev.ElapsedMS
		point.Interval.DurationMS = dt
		// Sleep/resume and counter resets form a gap, not a five-second sample.
		if dt > 0 && dt <= 2*SampleInterval.Milliseconds() && p.AllocatedBytes >= prev.Runtime.AllocatedBytes && p.GCTotal >= prev.Runtime.GCTotal && p.CPUSeconds >= prev.Runtime.CPUSeconds && p.GCCPUSeconds >= prev.Runtime.GCCPUSeconds && p.MutexWaitSeconds >= prev.Runtime.MutexWaitSeconds {
			point.Interval.Valid = true
			point.Interval.AllocatedBytes = p.AllocatedBytes - prev.Runtime.AllocatedBytes
			point.Interval.GCCycles = p.GCTotal - prev.Runtime.GCTotal
			point.Interval.GCCPUSeconds = p.GCCPUSeconds - prev.Runtime.GCCPUSeconds
			point.Interval.CPUSeconds = p.CPUSeconds - prev.Runtime.CPUSeconds
			point.Interval.MutexWaitSeconds = p.MutexWaitSeconds - prev.Runtime.MutexWaitSeconds
		} else if dt > 2*SampleInterval.Milliseconds() {
			point.MissedSamples += uint64(dt/SampleInterval.Milliseconds() - 1)
		}
	}
	if !point.Interval.Valid {
		gc, sched = histogram{}, histogram{}
	}
	describeHistograms(&point.Interval, gc, sched)
	point.CollectionMS = float64(time.Since(start)) / float64(time.Millisecond)
	s.append(record{snapshot: point, gc: gc, scheduler: sched})
}

func trendFor(p Snapshot) Trend {
	return Trend{Sequence: p.Sequence, SampledAtMS: p.SampledAtMS, ElapsedMS: p.ElapsedMS, HeapBytes: p.Runtime.HeapBytes, HeapMinBytes: p.Runtime.HeapBytes, HeapMaxBytes: p.Runtime.HeapBytes, Goroutines: p.Runtime.Goroutines, GoroutinesMin: p.Runtime.Goroutines, GoroutinesMax: p.Runtime.Goroutines, Samples: 1, Interval: p.Interval}
}

func (s *Service) append(r record) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.sequence++
	r.snapshot.Sequence = s.sequence
	r.snapshot = cloneSnapshot(r.snapshot)
	r.trend = trendFor(r.snapshot)
	s.raw.Set(s.sequence, r)
	s.previous, s.latest = s.latest, r.snapshot
	minute := r.snapshot.ElapsedMS / time.Minute.Milliseconds()
	if s.active.trend.Samples > 0 && minute != s.activeMinute {
		s.minuteSequence++
		s.minutes.Set(s.minuteSequence, s.active)
		s.active = record{}
	}
	s.activeMinute = minute
	if s.active.trend.Samples == 0 {
		s.active = r
		return
	}
	a := &s.active
	a.snapshot = r.snapshot
	a.trend.Sequence = r.trend.Sequence
	a.trend.SampledAtMS = r.trend.SampledAtMS
	a.trend.ElapsedMS = r.trend.ElapsedMS
	a.trend.HeapBytes = r.trend.HeapBytes
	a.trend.HeapMinBytes = min(a.trend.HeapMinBytes, r.trend.HeapBytes)
	a.trend.HeapMaxBytes = max(a.trend.HeapMaxBytes, r.trend.HeapBytes)
	a.trend.Goroutines = r.trend.Goroutines
	a.trend.GoroutinesMin = min(a.trend.GoroutinesMin, r.trend.Goroutines)
	a.trend.GoroutinesMax = max(a.trend.GoroutinesMax, r.trend.Goroutines)
	a.trend.Samples++
	if r.trend.Interval.Valid {
		x, y := &a.trend.Interval, r.trend.Interval
		if !x.Valid {
			*x = Interval{Valid: true}
		}
		x.DurationMS += y.DurationMS
		x.AllocatedBytes += y.AllocatedBytes
		x.GCCycles += y.GCCycles
		x.GCCPUSeconds += y.GCCPUSeconds
		x.CPUSeconds += y.CPUSeconds
		x.MutexWaitSeconds += y.MutexWaitSeconds
		for i := range a.gc {
			a.gc[i] += r.gc[i]
			a.scheduler[i] += r.scheduler[i]
		}
		describeHistograms(x, a.gc, a.scheduler)
	}
}

func cloneSnapshot(p Snapshot) Snapshot {
	p.Business.Users.Requests = append(p.Business.Users.Requests[:0:0], p.Business.Users.Requests...)
	p.Runtime.MemoryLimitBytes = clonePointer(p.Runtime.MemoryLimitBytes)
	p.Interval = cloneInterval(p.Interval)
	return p
}

func clonePointer[T any](value *T) *T {
	if value == nil {
		return nil
	}
	copy := *value
	return &copy
}

func cloneInterval(i Interval) Interval {
	i.GCPauseP50MS = clonePointer(i.GCPauseP50MS)
	i.GCPauseP95MS = clonePointer(i.GCPauseP95MS)
	i.GCPauseP99MS = clonePointer(i.GCPauseP99MS)
	i.SchedulerP95MS = clonePointer(i.SchedulerP95MS)
	i.SchedulerP99MS = clonePointer(i.SchedulerP99MS)
	return i
}

// View never invokes collectors. A refresh reads the latest published sample.
// The instance token prevents sequence collisions after an application restart.
func (s *Service) View(q Query) View {
	s.mu.RLock()
	defer s.mu.RUnlock()
	minutes := q.RangeMinutes
	if minutes <= 0 {
		minutes = 15
	}
	minutes = min(minutes, 24*60)
	if q.InstanceID != s.instanceID {
		q.AfterSequence = 0
	}
	v := View{InstanceID: s.instanceID, GoVersion: runtime.Version(), IntervalMS: SampleInterval.Milliseconds(), ResolutionMS: SampleInterval.Milliseconds(), RawRetentionMS: RawRetention.Milliseconds(), MinuteRetentionMS: MinuteRetention.Milliseconds(), RawPoints: s.raw.Len(), MinutePoints: s.minutes.Len(), Unsupported: append([]string{}, s.reader.unsupported...), Latest: cloneSnapshot(s.latest), History: []Trend{}}
	if s.previous.Sequence > 0 {
		p := cloneSnapshot(s.previous)
		v.Previous = &p
	}
	// Use current age as well as the latest point: a stopped collector must not
	// serve the active accumulator indefinitely after its retention window.
	cutoff := max(s.latest.ElapsedMS, time.Since(s.started).Milliseconds()) - int64(minutes)*time.Minute.Milliseconds()
	add := func(r record) {
		if r.trend.ElapsedMS >= cutoff && r.trend.Sequence > q.AfterSequence {
			t := r.trend
			t.Interval = cloneInterval(t.Interval)
			v.History = append(v.History, t)
		}
	}
	if minutes <= 120 {
		for seq := max(uint64(1), s.sequence-min(s.sequence, uint64(historyCapacity-1))); seq <= s.sequence; seq++ {
			if r, ok := s.raw.Get(seq); ok {
				add(r)
			}
		}
	} else {
		v.ResolutionMS = time.Minute.Milliseconds()
		for seq := max(uint64(1), s.minuteSequence-min(s.minuteSequence, uint64(historyCapacity-1))); seq <= s.minuteSequence; seq++ {
			if r, ok := s.minutes.Get(seq); ok {
				add(r)
			}
		}
		if s.active.trend.Samples > 0 {
			add(s.active)
		}
	}
	return v
}

func (s *Service) Close() error {
	s.once.Do(func() {
		if s.cancel != nil {
			s.cancel()
			<-s.done
		}
		_ = s.raw.Close()
		_ = s.minutes.Close()
	})
	return nil
}

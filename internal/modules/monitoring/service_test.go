package monitoring

import (
	"context"
	"encoding/json"
	"errors"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/cry5tallize/xhs_spider_desktop/internal/cachex"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/userspace"
)

func sampleAt(ms int64, heap uint64) record {
	var gc histogram
	gc[6] = 2
	i := Interval{Valid: true, DurationMS: 5000, AllocatedBytes: 100, GCCycles: 1}
	describeHistograms(&i, gc, histogram{})
	return record{snapshot: Snapshot{SampledAtMS: 1700000000000 + ms, ElapsedMS: ms, Runtime: RuntimePoint{HeapBytes: heap, Goroutines: 20}, Interval: i, Business: Business{Users: userspace.CacheMetrics{Requests: []userspace.RequestMetrics{{Kind: "profile", Requests: 1}}}}}, gc: gc}
}

func TestHistoryIsBoundedOrderedAndIncremental(t *testing.T) {
	s := newService()
	defer s.Close()
	for i := 0; i < 20000; i++ {
		s.append(sampleAt(int64(i)*5000, uint64(i)))
	}
	v := s.View(Query{RangeMinutes: 120})
	if v.RawPoints > historyCapacity || v.MinutePoints > historyCapacity || len(v.History) != historyCapacity {
		t.Fatalf("unbounded history: %d %d %d", v.RawPoints, v.MinutePoints, len(v.History))
	}
	for i := 1; i < len(v.History); i++ {
		if v.History[i].Sequence != v.History[i-1].Sequence+1 {
			t.Fatal("history not ordered")
		}
	}
	delta := s.View(Query{RangeMinutes: 120, InstanceID: v.InstanceID, AfterSequence: v.Latest.Sequence - 2})
	if len(delta.History) != 2 {
		t.Fatal("incremental history", len(delta.History))
	}
	reset := s.View(Query{RangeMinutes: 120, InstanceID: "old-instance", AfterSequence: v.Latest.Sequence})
	if len(reset.History) == 0 {
		t.Fatal("instance mismatch failed to reset cursor")
	}
	long := s.View(Query{RangeMinutes: 999999})
	if long.ResolutionMS != 60000 || len(long.History) > historyCapacity {
		t.Fatal("long-range resolution/capacity", len(long.History))
	}
}

func TestMinuteRollupMergesHistogramsNotPercentiles(t *testing.T) {
	s := newService()
	defer s.Close()
	a := sampleAt(0, 100)
	a.gc = histogram{}
	a.gc[1] = 99
	describeHistograms(&a.snapshot.Interval, a.gc, histogram{})
	b := sampleAt(5000, 300)
	b.gc = histogram{}
	b.gc[15] = 1
	describeHistograms(&b.snapshot.Interval, b.gc, histogram{})
	s.append(a)
	s.append(b)
	s.append(sampleAt(60000, 200))
	v := s.View(Query{RangeMinutes: 360})
	if len(v.History) != 2 {
		t.Fatal("minute history", len(v.History))
	}
	p := v.History[0]
	if p.Samples != 2 || p.HeapMinBytes != 100 || p.HeapMaxBytes != 300 || p.Interval.GCPauseSamples != 100 || p.Interval.DurationMS != 10000 || p.Interval.AllocatedBytes != 200 {
		t.Fatalf("incorrect rollup: %+v", p)
	}
	if p.Interval.GCPauseP95MS == nil || *p.Interval.GCPauseP95MS != .002 {
		t.Fatal("percentiles were averaged rather than histogram-merged", p.Interval.GCPauseP95MS)
	}
}

func TestReturnedDataDoesNotAliasHistory(t *testing.T) {
	s := newService()
	defer s.Close()
	r := sampleAt(0, 100)
	limit := uint64(1024)
	r.snapshot.Runtime.MemoryLimitBytes = &limit
	s.append(r)
	r.snapshot.Business.Users.Requests[0].Requests = 500
	v := s.View(Query{})
	v.Latest.Business.Users.Requests[0].Requests = 999
	*v.Latest.Runtime.MemoryLimitBytes = 999
	*v.Latest.Interval.GCPauseP95MS = 999
	*v.History[0].Interval.GCPauseP95MS = 999
	next := s.View(Query{})
	if next.Latest.Business.Users.Requests[0].Requests != 1 || *next.Latest.Runtime.MemoryLimitBytes != 1024 || *next.History[0].Interval.GCPauseP95MS == 999 {
		t.Fatal("mutable data escaped")
	}
}

func TestExpiredPointsAndGapsAreNotFilled(t *testing.T) {
	s := newService()
	defer s.Close()
	s.append(sampleAt(0, 100))
	s.append(sampleAt(5000, 200))
	s.append(sampleAt(20000, 300))
	s.raw.Delete(2)
	v := s.View(Query{})
	if len(v.History) != 2 || v.History[1].Sequence != 3 {
		t.Fatal("missing history was filled", v.History)
	}
	s.started = time.Now().Add(-25 * time.Hour)
	if len(s.View(Query{RangeMinutes: 1440}).History) != 0 {
		t.Fatal("stale active bucket escaped retention")
	}
}

func TestRealCollectorPartialFailureAndClose(t *testing.T) {
	s := Start(context.Background(), func() (Business, error) { return Business{}, errors.New("business unavailable") })
	v := s.View(Query{})
	if v.Latest.Runtime.HeapBytes == 0 || v.Latest.Sequence != 1 || v.Latest.Interval.Valid || v.Latest.BusinessError == "" || v.Latest.Interval.GCPauseP95MS != nil {
		t.Fatal("invalid first sample", v.Latest)
	}
	if _, err := json.Marshal(v); err != nil {
		t.Fatal("non-JSON metric", err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-s.done:
	default:
		t.Fatal("collector not stopped")
	}
}

func TestConcurrentHistoryReadsAndWrites(t *testing.T) {
	s := newService()
	defer s.Close()
	var wg sync.WaitGroup
	for j := 0; j < 4; j++ {
		wg.Go(func() {
			for i := 0; i < 50; i++ {
				v := s.View(Query{})
				_, _ = json.Marshal(v)
			}
		})
	}
	for i := 0; i < 200; i++ {
		s.append(sampleAt(int64(i)*5000, 100))
	}
	wg.Wait()
}

func TestHistogramEmptyAndOverflow(t *testing.T) {
	var h histogram
	if h.percentile(.95) != nil {
		t.Fatal("empty histogram became zero")
	}
	h[31] = 1
	if h.percentile(.95) != nil {
		t.Fatal("unbounded bucket became finite latency")
	}
}

func TestCacheTTLUsesExistingCachex(t *testing.T) {
	s := newService()
	defer s.Close()
	_ = s.raw.Close()
	s.raw = cachex.New(cachex.HotConfig[uint64, record]{Algorithm: cachex.FIFO, Capacity: 3, TTL: time.Nanosecond})
	s.append(sampleAt(0, 100))
	// Explicitly backdate expiry instead of relying on sub-clock-resolution TTL.
	r, _ := s.raw.Get(1)
	s.raw.SetWithTTL(1, r, -time.Nanosecond)
	if len(s.View(Query{}).History) != 0 {
		t.Fatal("expired cache entry returned")
	}
}

func TestHistoryMemoryBudget(t *testing.T) {
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	s := newService()
	defer s.Close()
	for i := 0; i < 20000; i++ {
		s.append(sampleAt(int64(i)*5000, 100))
	}
	runtime.GC()
	runtime.ReadMemStats(&after)
	used := int64(after.HeapAlloc) - int64(before.HeapAlloc)
	t.Logf("bounded history heap delta: %.2f MiB", float64(used)/1048576)
	if used > 16*1048576 {
		t.Fatal("monitoring history exceeds 16 MiB budget", used)
	}
	runtime.KeepAlive(s)
}

func BenchmarkCollection(b *testing.B) {
	s := newService()
	defer s.Close()
	source := func() (Business, error) { return Business{}, nil }
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		s.collect(source)
	}
}

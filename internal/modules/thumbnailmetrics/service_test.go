package thumbnailmetrics

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
)

type memoryRepository struct {
	mu     sync.Mutex
	totals Totals
	recent []Attempt
	fail   bool
	seen   map[string]bool
}

func (r *memoryRepository) Load(context.Context) (Totals, []Attempt, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.totals, append([]Attempt(nil), r.recent...), nil
}
func (r *memoryRepository) Append(_ context.Context, batch []Attempt) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.fail {
		return errors.New("disk unavailable")
	}
	if r.seen == nil {
		r.seen = make(map[string]bool)
	}
	for _, a := range batch {
		if !r.seen[a.ID] {
			r.seen[a.ID] = true
			r.totals.Add(a)
			r.recent = appendRecent(r.recent, a)
		}
	}
	return nil
}

func TestServiceRestoresHistoryAndFlushesOnClose(t *testing.T) {
	repo := &memoryRepository{}
	s, err := New(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	s.Record(Attempt{ID: "a", AtMS: 1, Status: "native_success", NativeAttempted: true, NativeSucceeded: true, NativeDurationMS: 0.25, TotalDurationMS: 0.5})
	s.Record(Attempt{ID: "b", AtMS: 2, Status: "ffmpeg_fallback_success", NativeAttempted: true, FFmpegAttempted: true, FFmpegSucceeded: true, NativeDurationMS: 1.25, FFmpegDurationMS: 10})
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	restarted, err := New(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	defer restarted.Close()
	v := restarted.Snapshot()
	if v.Session.Attempts != 0 || v.Lifetime.Attempts != 2 || v.Lifetime.NativeDurationMS != 1.5 || v.Lifetime.Fallbacks != 1 || len(v.Recent) != 2 || v.Pending != 0 {
		t.Fatalf("restored snapshot: %+v", v)
	}
	v.Recent[0].Status = "mutated"
	if restarted.Snapshot().Recent[0].Status != "native_success" {
		t.Fatal("snapshot aliases internal recent records")
	}
	s.Record(Attempt{ID: "closed", NativeAttempted: true})
	if s.Snapshot().Session.Attempts != 2 {
		t.Fatal("record accepted after close")
	}
}

func TestServiceBoundsQueueAndRecoversWithoutLosingSessionCounts(t *testing.T) {
	repo := &memoryRepository{fail: true}
	s, err := New(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	for i := 0; i < QueueCapacity+3; i++ {
		s.Record(Attempt{ID: fmt.Sprint(i), NativeAttempted: true, Status: "failed"})
	}
	if err := s.flush(); err == nil {
		t.Fatal("expected storage failure")
	}
	v := s.Snapshot()
	if v.Pending != QueueCapacity || v.Dropped != 3 || v.Session.Failures != QueueCapacity+3 || v.Lifetime.Failures != QueueCapacity || v.PersistenceError == "" || len(v.SessionRecent) != 32 {
		t.Fatalf("bounded queue: %+v", v)
	}
	repo.mu.Lock()
	repo.fail = false
	repo.mu.Unlock()
	if err := s.flush(); err != nil {
		t.Fatal(err)
	}
	v = s.Snapshot()
	if v.Pending != 0 || v.PersistenceError != "" || repo.totals.Attempts != QueueCapacity {
		t.Fatalf("recovery: %+v", v)
	}
}

func TestServiceConcurrentRecordsAndCancellationAccounting(t *testing.T) {
	s, err := New(context.Background(), &memoryRepository{})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	var wg sync.WaitGroup
	for i := 0; i < 100; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			s.Record(Attempt{ID: fmt.Sprint(i), NativeAttempted: true, Status: "timed_out"})
			_ = s.Snapshot()
		}(i)
	}
	wg.Wait()
	v := s.Snapshot()
	if v.Session.Cancellations != 100 || v.Session.Failures != 0 || v.Pending != 100 {
		t.Fatalf("concurrent totals: %+v", v)
	}
}

func TestServiceReportsFinalFlushFailure(t *testing.T) {
	s, err := New(context.Background(), &memoryRepository{fail: true})
	if err != nil {
		t.Fatal(err)
	}
	s.Record(Attempt{ID: "a", NativeAttempted: true})
	if err := s.Close(); err == nil {
		t.Fatal("lost pending writes without reporting failure")
	}
}

func TestServiceDrainsNewRecordsAfterFrozenRetryBatch(t *testing.T) {
	repo := &memoryRepository{fail: true}
	s, err := New(context.Background(), repo)
	if err != nil {
		t.Fatal(err)
	}
	s.Record(Attempt{ID: "retry", NativeAttempted: true})
	if err := s.flush(); err == nil {
		t.Fatal("expected write failure")
	}
	s.Record(Attempt{ID: "new", NativeAttempted: true})
	repo.mu.Lock()
	repo.fail = false
	repo.mu.Unlock()
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}
	if repo.totals.Attempts != 2 || s.Snapshot().Pending != 0 {
		t.Fatal("new records were stranded behind retry batch")
	}
}

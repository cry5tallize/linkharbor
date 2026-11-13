package thumbnailmetrics

import (
	"context"
	"errors"
	"sync"
	"time"
)

const QueueCapacity = 256

type Repository interface {
	Load(context.Context) (Totals, []Attempt, error)
	Append(context.Context, []Attempt) error
}

// Service owns one bounded retry queue and one writer. Producers never perform SQL.
type Service struct {
	mu        sync.Mutex
	flushMu   sync.Mutex
	repo      Repository
	value     Snapshot
	queue     []Attempt
	retrySize int
	stop      chan struct{}
	done      chan struct{}
	closed    bool
	once      sync.Once
	closeErr  error
}

func New(ctx context.Context, repo Repository) (*Service, error) {
	s := &Service{repo: repo, stop: make(chan struct{}), done: make(chan struct{})}
	if repo != nil {
		totals, recent, err := repo.Load(ctx)
		if err != nil {
			return nil, err
		}
		s.value.Lifetime, s.value.Recent, s.value.Persistent = totals, recent, true
	}
	go s.run()
	return s, nil
}

func (s *Service) SetUnavailable() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.value.PersistenceError = "指标数据库不可用；当前仅保留本次运行数据，请重启后重试。"
}

func appendRecent(recent []Attempt, a Attempt) []Attempt {
	recent = append(recent, a)
	if len(recent) > 32 {
		copy(recent, recent[len(recent)-32:])
		recent = recent[:32]
	}
	return recent
}

func (s *Service) Record(a Attempt) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.value.Session.Add(a)
	s.value.SessionRecent = appendRecent(s.value.SessionRecent, a)
	if s.repo == nil {
		return
	}
	if len(s.queue) == QueueCapacity {
		s.value.Dropped++
		return
	}
	s.value.Lifetime.Add(a)
	s.value.Recent = appendRecent(s.value.Recent, a)
	s.queue = append(s.queue, a)
}

func (s *Service) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	v := s.value
	v.Pending = len(s.queue)
	v.Recent = append([]Attempt(nil), v.Recent...)
	v.SessionRecent = append([]Attempt(nil), v.SessionRecent...)
	return v
}

func (s *Service) flush() error {
	s.flushMu.Lock()
	defer s.flushMu.Unlock()
	s.mu.Lock()
	size := len(s.queue)
	if s.retrySize > 0 {
		size = s.retrySize
	}
	batch := append([]Attempt(nil), s.queue[:size]...)
	s.mu.Unlock()
	if len(batch) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	err := s.repo.Append(ctx, batch)
	s.mu.Lock()
	defer s.mu.Unlock()
	if err != nil {
		s.retrySize = len(batch)
		s.value.PersistenceError = "指标写入失败，正在保留待写记录并重试。"
		return err
	}
	s.queue = append(s.queue[:0], s.queue[len(batch):]...)
	s.retrySize = 0
	s.value.PersistenceError = ""
	return nil
}

func (s *Service) run() {
	defer close(s.done)
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	maintenance := time.NewTicker(time.Hour)
	defer maintenance.Stop()
	for {
		select {
		case <-ticker.C:
			_ = s.flush()
		case <-maintenance.C:
			if repo, ok := s.repo.(interface{ Prune(context.Context) error }); ok {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				err := repo.Prune(ctx)
				cancel()
				s.mu.Lock()
				if err != nil {
					s.value.PersistenceError = "历史记录清理失败，将在后续重试。"
				} else if len(s.queue) == 0 {
					s.value.PersistenceError = ""
				}
				s.mu.Unlock()
			}
		case <-s.stop:
			for {
				if s.closeErr = s.flush(); s.closeErr != nil {
					break
				}
				s.mu.Lock()
				remaining := len(s.queue)
				s.mu.Unlock()
				if remaining == 0 {
					break
				}
			}
			return
		}
	}
}

func (s *Service) Close() error {
	s.once.Do(func() {
		s.mu.Lock()
		s.closed = true
		s.mu.Unlock()
		close(s.stop)
		<-s.done
		if s.closeErr != nil {
			s.closeErr = errors.New("flush thumbnail metrics: pending records could not be persisted")
		}
	})
	return s.closeErr
}

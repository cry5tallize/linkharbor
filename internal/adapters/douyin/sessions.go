package douyin

import (
	"context"
	"errors"
	"github.com/cry5tallize/linkharbor/internal/modules/site"
	"sync"
	"time"

	"github.com/cry5tallize/linkharbor/internal/modules/accounts"
	dysdk "github.com/cry5tallize/linkharbor/internal/platform/douyin"
)

type CookieSource interface {
	SessionAccount(context.Context, string) (accounts.Account, error)
	ReadCookie(context.Context, string) (string, int64, error)
}
type sessionEntry struct {
	client      *dysdk.Client
	version     int64
	ctx         context.Context
	cancel      context.CancelCauseFunc
	refs        int
	retired     bool
	requestSlot chan struct{}
	nextAt      time.Time
}

// Sessions owns cached clients. Retirement cancels requests immediately but
// closes the transport only after its last lease is released.
type Sessions struct {
	mu        sync.Mutex
	ctx       context.Context
	source    CookieSource
	entries   map[string]*sessionEntry
	leases    sync.WaitGroup
	closed    bool
	closeErr  error
	closeOnce sync.Once
	newClient func(string) (*dysdk.Client, error)
	requests  chan struct{}
	interval  time.Duration
}
type Lease struct {
	Client      *dysdk.Client
	Context     context.Context
	Version     int64
	release     func()
	once        sync.Once
	requestSlot chan struct{}
	globalSlot  chan struct{}
	entry       *sessionEntry
	interval    time.Duration
}

func (l *Lease) Release() { l.once.Do(l.release) }
func NewSessions(ctx context.Context, source CookieSource) *Sessions {
	return &Sessions{interval: time.Second, ctx: ctx, source: source, entries: make(map[string]*sessionEntry), requests: make(chan struct{}, 2), newClient: func(cookie string) (*dysdk.Client, error) {
		return dysdk.New(dysdk.Config{Cookie: cookie, Logger: dysdk.NewNoopLogger()})
	}}
}
func (s *Sessions) retire(e *sessionEntry, cause error) {
	if e.retired {
		return
	}
	e.retired = true
	e.cancel(cause)
	if e.refs == 0 {
		e.client.Close()
	}
}
func (s *Sessions) Invalidate(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := s.entries[id]; e != nil {
		delete(s.entries, id)
		s.retire(e, accounts.ErrChanged)
	}
}
func (s *Sessions) Acquire(caller context.Context, id string) (*Lease, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.ctx.Err() != nil {
		return nil, errors.New("账号会话管理器已关闭")
	}
	if err := caller.Err(); err != nil {
		return nil, err
	}
	// Read under the cache lock so a concurrent post-commit invalidation cannot
	// miss a client being created from an older credential version.
	a, err := s.source.SessionAccount(caller, id)
	if err != nil {
		return nil, err
	}
	if a.Platform != site.Douyin || !a.Enabled || !a.HasCookie {
		return nil, accounts.ErrDisabled
	}
	e := s.entries[id]
	if e != nil && e.version != a.CredentialVersion {
		delete(s.entries, id)
		s.retire(e, accounts.ErrChanged)
		e = nil
	}
	if e == nil {
		cookie, version, err := s.source.ReadCookie(caller, id)
		if err != nil {
			return nil, err
		}
		if version != a.CredentialVersion {
			return nil, accounts.ErrChanged
		}
		client, err := s.newClient(cookie)
		if err != nil {
			return nil, errors.New("无法创建账号会话，请更新 Cookie")
		}
		ctx, cancel := context.WithCancelCause(s.ctx)
		e = &sessionEntry{client: client, version: version, ctx: ctx, cancel: cancel, requestSlot: make(chan struct{}, 1)}
		s.entries[id] = e
	}
	e.refs++
	s.leases.Add(1)
	ctx, cancel := context.WithCancelCause(caller)
	stop := context.AfterFunc(e.ctx, func() { cancel(context.Cause(e.ctx)) })
	return &Lease{Client: e.client, Context: ctx, Version: e.version, entry: e, interval: s.interval, requestSlot: e.requestSlot, globalSlot: s.requests, release: func() {
		stop()
		cancel(context.Canceled)
		s.mu.Lock()
		e.refs--
		if e.retired && e.refs == 0 {
			e.client.Close()
		}
		s.mu.Unlock()
		s.leases.Done()
	}}, nil
}

// Request serializes APIs per credential session and caps all API calls at two.
// Waiting holds only a lease, and cancellation also interrupts the wait.
func (l *Lease) Request() (func(), error) {
	select {
	case <-l.Context.Done():
		return nil, l.Context.Err()
	case l.requestSlot <- struct{}{}:
	}
	select {
	case <-l.Context.Done():
		<-l.requestSlot
		return nil, l.Context.Err()
	case l.globalSlot <- struct{}{}:
	}
	var once sync.Once
	release := func() { once.Do(func() { <-l.globalSlot; <-l.requestSlot }) }
	delay := time.Until(l.entry.nextAt)
	if delay > 0 {
		timer := time.NewTimer(delay)
		defer timer.Stop()
		select {
		case <-l.Context.Done():
			release()
			return nil, l.Context.Err()
		case <-timer.C:
		}
	}
	l.entry.nextAt = time.Now().Add(l.interval)
	if err := l.Context.Err(); err != nil {
		release()
		return nil, err
	}
	return release, nil
}
func (s *Sessions) Close() error {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		for id, e := range s.entries {
			delete(s.entries, id)
			s.retire(e, context.Canceled)
		}
		s.mu.Unlock()
		s.leases.Wait()
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closeErr
}

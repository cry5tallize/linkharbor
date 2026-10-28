package ks

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"time"

	"github.com/cry5tallize/xhs_spider_desktop/internal/ks/kuaishou"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/accounts"
)

// CookieSource is the account port. *accounts.Service already satisfies it.
type CookieSource interface {
	SessionAccount(context.Context, string) (accounts.Account, error)
	ReadCookie(context.Context, string) (string, int64, error)
}

// Settings are the per-client limits. Kuaishou challenges a client that looks
// automated long before it answers with an error, so the rate is opt-out, not
// opt-in: an unlimited default is how a working session gets blocked.
type Settings struct {
	// RequestsPerSecond caps outbound API calls. Zero means DefaultRate.
	RequestsPerSecond float64
	// MaxRetries is how many times a retryable network or 5xx failure is
	// retried. Risk control and 429 are never retried by the library.
	MaxRetries int
	// Timeout bounds one request. Zero means the library default of 20s.
	Timeout time.Duration
}

// DefaultRate is one request per second, the rate the library recommends
// starting from.
const DefaultRate = 1

func (s Settings) normalized() Settings {
	if s.RequestsPerSecond <= 0 {
		s.RequestsPerSecond = DefaultRate
	}
	return s
}

type session struct {
	client  *kuaishou.Client
	close   func()
	version int64
	ctx     context.Context
	cancel  context.CancelCauseFunc
	refs    int
	retired bool
}

// Sessions owns one Kuaishou client per account. Retirement cancels in-flight
// work immediately but only releases the transport once its last lease is gone.
type Sessions struct {
	mu           sync.Mutex
	ctx          context.Context
	source       CookieSource
	settings     Settings
	entries      map[string]*session
	leases       sync.WaitGroup
	closed       bool
	closeErr     error
	closeOnce    sync.Once
	newTransport func() (http.RoundTripper, error)
}

// NewSessions creates the manager. It starts no goroutines and makes no request.
func NewSessions(ctx context.Context, source CookieSource, settings Settings) *Sessions {
	return &Sessions{ctx: ctx, source: source, settings: settings.normalized(), entries: map[string]*session{},
		newTransport: func() (http.RoundTripper, error) { return kuaishou.ChromeTransport("") }}
}

// Lease is one borrowed client. Release must be called exactly once.
type Lease struct {
	Client  *kuaishou.Client
	Context context.Context
	Version int64
	release func()
	once    sync.Once
}

// Release returns the client to the manager.
func (l *Lease) Release() { l.once.Do(l.release) }

// CookieHealth reports whether the credential behind the account still carries
// usable tickets. The live and www sites hold separate tickets, so a work parse
// can work while the image-set path is already unusable.
func (s *Sessions) CookieHealth(account string) (kuaishou.CookieHealth, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	entry := s.entries[account]
	if entry == nil {
		return kuaishou.CookieHealth{}, false
	}
	return entry.client.CookieHealth(), true
}

func (s *Sessions) retire(entry *session, cause error) {
	if entry.retired {
		return
	}
	entry.retired = true
	entry.cancel(cause)
	if entry.refs == 0 {
		entry.close()
	}
}

// Invalidate drops the client for one account, for example after the cookie was
// replaced. In-flight leases keep working until they release.
func (s *Sessions) Invalidate(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if entry := s.entries[id]; entry != nil {
		delete(s.entries, id)
		s.retire(entry, accounts.ErrChanged)
	}
}

// Acquire borrows the client for one account, creating it on first use or when
// the credential version moved on.
func (s *Sessions) Acquire(caller context.Context, id string) (*Lease, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed || s.ctx.Err() != nil {
		return nil, errors.New("快手会话管理器已关闭")
	}
	if err := caller.Err(); err != nil {
		return nil, err
	}
	// Read the account under the cache lock so a credential replacement cannot
	// race the creation of a client from the previous version.
	account, err := s.source.SessionAccount(caller, id)
	if err != nil {
		return nil, err
	}
	if !account.Enabled || !account.HasCookie {
		return nil, accounts.ErrDisabled
	}
	entry := s.entries[id]
	if entry != nil && entry.version != account.CredentialVersion {
		delete(s.entries, id)
		s.retire(entry, accounts.ErrChanged)
		entry = nil
	}
	if entry == nil {
		cookie, version, err := s.source.ReadCookie(caller, id)
		if err != nil {
			return nil, err
		}
		client, closer, err := s.newClient(cookie)
		if err != nil {
			return nil, errors.New("无法创建快手会话，请检查 Cookie 格式")
		}
		ctx, cancel := context.WithCancelCause(s.ctx)
		entry = &session{client: client, close: closer, version: version, ctx: ctx, cancel: cancel}
		s.entries[id] = entry
	}
	entry.refs++
	s.leases.Add(1)
	ctx, cancel := context.WithCancelCause(caller)
	stop := context.AfterFunc(entry.ctx, func() { cancel(context.Cause(entry.ctx)) })
	return &Lease{Client: entry.client, Context: ctx, Version: entry.version, release: func() {
		stop()
		cancel(context.Canceled)
		s.mu.Lock()
		entry.refs--
		if entry.retired && entry.refs == 0 {
			entry.close()
		}
		s.mu.Unlock()
		s.leases.Done()
	}}, nil
}

// newClient builds a client and the function that releases its connections.
//
// The transport is built here rather than by the library so this package owns
// the idle-connection lifetime: the Kuaishou client exposes no Close.
func (s *Sessions) newClient(cookie string) (*kuaishou.Client, func(), error) {
	transport, err := s.newTransport()
	if err != nil {
		return nil, nil, err
	}
	client, err := kuaishou.NewClient(kuaishou.Config{
		Cookie:            cookie,
		Transport:         transport,
		Timeout:           s.settings.Timeout,
		RequestsPerSecond: s.settings.RequestsPerSecond,
		MaxRetries:        s.settings.MaxRetries,
		Burst:             1,
	})
	if err != nil {
		closeTransport(transport)
		return nil, nil, err
	}
	return client, func() { closeTransport(transport) }, nil
}

func closeTransport(transport http.RoundTripper) {
	if closer, ok := transport.(interface{ CloseIdleConnections() }); ok {
		closer.CloseIdleConnections()
	}
}

// Close retires every client and waits for outstanding leases to release.
func (s *Sessions) Close() error {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		for id, entry := range s.entries {
			delete(s.entries, id)
			s.retire(entry, context.Canceled)
		}
		s.mu.Unlock()
		s.leases.Wait()
	})
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.closeErr
}

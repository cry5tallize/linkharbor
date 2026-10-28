package kuaishou

import (
	"context"
	"strings"
	"sync"
	"time"
)

// WebweaponTicketTTL is how long the kwscode/kwssectoken pair stays valid.
//
// The pair is issued by the page SDK and expires after six minutes. A browser
// deletes both cookies at that point and the SDK re-issues them; it never sends
// an expired pair. Keeping a stale pair alive in a static cookie string is
// therefore a signal a real browser cannot produce, which is why this package
// drops them instead.
const WebweaponTicketTTL = 6 * time.Minute

// Webweapon cookie names.
const (
	cookieFingerprint = "kwfv1"
	cookieSecCode     = "kwscode"
	cookieSecToken    = "kwssectoken"
)

// CookieSource supplies the Cookie header value for each request.
//
// Implement it to refresh credentials without rebuilding the Client, for
// example by reading them from an embedded browser that keeps the page SDK
// running. Returning an empty string is valid and means "anonymous".
type CookieSource interface {
	Cookie(ctx context.Context) (string, error)
}

// StaticCookie is a CookieSource backed by a fixed string.
type StaticCookie string

// Cookie returns the fixed value.
func (s StaticCookie) Cookie(context.Context) (string, error) { return string(s), nil }

// cookiePair preserves one entry of the Cookie header. Duplicate names are kept
// because Chrome sends the same name more than once when the values have
// different path scopes, and the order is part of the wire shape.
type cookiePair struct {
	Name  string
	Value string
}

func parseCookie(raw string) []cookiePair {
	pairs := make([]cookiePair, 0, 16)
	for _, part := range strings.Split(raw, ";") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		name, value, ok := strings.Cut(part, "=")
		if !ok {
			continue
		}
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		pairs = append(pairs, cookiePair{Name: name, Value: strings.TrimSpace(value)})
	}
	return pairs
}

// CookieHealth reports what the client knows about its credential.
//
// A GUI can surface this to tell the user their pasted cookie has gone stale
// instead of leaving them to guess why requests started failing.
type CookieHealth struct {
	// HasFingerprint reports whether kwfv1 is present. It doubles as the kww
	// header value when no page snapshot is available.
	HasFingerprint bool
	// HasTickets reports whether kwscode and kwssectoken are present.
	HasTickets bool
	// TicketAge is how long the current pair has been observed.
	TicketAge time.Duration
	// TicketsExpired reports whether the pair has passed WebweaponTicketTTL.
	TicketsExpired bool
	// TicketTTL is the configured lifetime, for display.
	TicketTTL time.Duration
}

// cookieState holds the current credential and tracks ticket age.
type cookieState struct {
	mu        sync.Mutex
	pairs     []cookiePair
	raw       string
	seenAt    time.Time
	keepStale bool
}

func newCookieState(raw string, now time.Time) *cookieState {
	state := &cookieState{}
	state.update(raw, now)
	return state
}

// update replaces the credential, resetting the ticket clock only when the
// value actually changed.
func (c *cookieState) update(raw string, now time.Time) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if raw == c.raw {
		return
	}
	c.raw = raw
	c.pairs = parseCookie(raw)
	c.seenAt = now
}

// header renders the Cookie header for one request, dropping an expired
// security ticket pair unless the caller opted to keep it.
func (c *cookieState) header(now time.Time) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	expired := c.expiredLocked(now) && !c.keepStale
	parts := make([]string, 0, len(c.pairs))
	for _, pair := range c.pairs {
		if expired && (pair.Name == cookieSecCode || pair.Name == cookieSecToken) {
			continue
		}
		parts = append(parts, pair.Name+"="+pair.Value)
	}
	return strings.Join(parts, "; ")
}

// value returns the last value stored for name, matching how a browser resolves
// duplicates on the wire.
func (c *cookieState) value(name string) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.valueLocked(name)
}

func (c *cookieState) valueLocked(name string) string {
	for i := len(c.pairs) - 1; i >= 0; i-- {
		if c.pairs[i].Name == name {
			return c.pairs[i].Value
		}
	}
	return ""
}

// kww returns the page-level webweapon snapshot.
//
// Without a live page this can only be the stored kwfv1: a freshly loaded page
// freezes exactly that value as its kww header. Once the cookie rotates the two
// diverge, which a caller with an embedded browser can model by supplying its
// own header instead.
func (c *cookieState) kww() string {
	return c.value(cookieFingerprint)
}

func (c *cookieState) hasTickets() bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.hasTicketsLocked()
}

func (c *cookieState) hasTicketsLocked() bool {
	return c.valueLocked(cookieSecCode) != "" && c.valueLocked(cookieSecToken) != ""
}

func (c *cookieState) expired(now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.expiredLocked(now)
}

func (c *cookieState) expiredLocked(now time.Time) bool {
	if !c.hasTicketsLocked() || c.seenAt.IsZero() {
		return false
	}
	return now.Sub(c.seenAt) >= WebweaponTicketTTL
}

// health reports the current credential state.
func (c *cookieState) health(now time.Time) CookieHealth {
	c.mu.Lock()
	defer c.mu.Unlock()
	health := CookieHealth{
		HasFingerprint: c.valueLocked(cookieFingerprint) != "",
		HasTickets:     c.hasTicketsLocked(),
		TicketTTL:      WebweaponTicketTTL,
	}
	if health.HasTickets && !c.seenAt.IsZero() {
		health.TicketAge = now.Sub(c.seenAt)
		health.TicketsExpired = health.TicketAge >= WebweaponTicketTTL
	}
	return health
}

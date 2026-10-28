package ks

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"sync"

	"github.com/cry5tallize/xhs_spider_desktop/internal/ks/kuaishou"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/site"
)

// Expander follows Kuaishou share links without any account.
//
// A share link is a redirect whose target is public, so expansion needs a client
// but no cookie. Keeping it out of Sessions means expanding a link can never
// borrow, log or leak an account credential.
type Expander struct {
	mu           sync.Mutex
	settings     Settings
	client       *kuaishou.Client
	close        func()
	closed       bool
	newTransport func() (http.RoundTripper, error)
}

// NewExpander creates the expander. It opens no connection until first use.
func NewExpander(settings Settings) *Expander {
	return &Expander{settings: settings.normalized(),
		newTransport: func() (http.RoundTripper, error) { return kuaishou.ChromeTransport("") }}
}

// Expand returns the canonical work page for input.
//
// A link that already names a work is normalised and returned without a request,
// so callers may pass any accepted form. A share link costs one redirect hop
// chain, bounded by the Kuaishou client to its own hosts.
//
// The result keeps everything the reference held, including the author eid: a
// caller re-parses what comes back, and flattening a /u/<eid>/<photoId> link into
// a bare /short-video/<photoId> one would lose the only input an image set can be
// fetched with.
func (e *Expander) Expand(ctx context.Context, input string) (string, error) {
	ref, err := kuaishou.ParseWorkInput(strings.TrimSpace(input))
	if err != nil {
		return "", &linkError{message: "链接里没有快手作品 ID"}
	}
	if ref.Resolved() {
		return site.KuaishouWorkURL(ref.ID, ref.EID), nil
	}
	client, err := e.clientFor()
	if err != nil {
		return "", err
	}
	resolved, err := client.ResolveWorkInput(ctx, input)
	if err != nil {
		if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
			return "", err
		}
		return "", &linkError{message: "快手短链没能打开，请检查链接是否有效"}
	}
	if !resolved.Resolved() {
		return "", &linkError{message: "快手短链没有指向作品页，请打开后复制地址栏链接"}
	}
	return site.KuaishouWorkURL(resolved.ID, resolved.EID), nil
}

// linkError marks a failure that no retry can fix, so the worker records the
// source as failed instead of treating it as a network problem.
type linkError struct{ message string }

func (e *linkError) Error() string { return e.message }

func (e *Expander) clientFor() (*kuaishou.Client, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return nil, errors.New("快手链接解析器已关闭")
	}
	if e.client != nil {
		return e.client, nil
	}
	transport, err := e.newTransport()
	if err != nil {
		return nil, err
	}
	client, err := kuaishou.NewClient(kuaishou.Config{
		Transport:         transport,
		Timeout:           e.settings.Timeout,
		RequestsPerSecond: e.settings.RequestsPerSecond,
		MaxRetries:        e.settings.MaxRetries,
		Burst:             1,
	})
	if err != nil {
		closeTransport(transport)
		return nil, err
	}
	e.client, e.close = client, func() { closeTransport(transport) }
	return client, nil
}

// Close releases the expander's connections. Expansion after Close fails.
func (e *Expander) Close() error {
	e.mu.Lock()
	defer e.mu.Unlock()
	if e.closed {
		return nil
	}
	e.closed = true
	if e.close != nil {
		e.close()
	}
	e.client, e.close = nil, nil
	return nil
}

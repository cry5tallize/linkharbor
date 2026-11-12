package douyin

import (
	"context"
	"crypto/rand"
	"sync"
	"time"
)

const msTokenAlphabet = "ABCDEFGHIGKLMNOPQRSTUVWXYZabcdefghigklmnopqrstuvwxyz0123456789="

// MSTokenProvider is the extension point for dynamic msToken acquisition.
// When Config.MSTokenProvider is nil and DisableDynamicMSToken is false, the
// SDK uses the built-in mssdk /web/r/token chain.  RandomMSTokenProvider is an
// explicit network-free alternative.
type MSTokenProvider interface {
	Token(ctx context.Context) (string, error)
}

// RandomMSTokenProvider returns a random 107-character token.
type RandomMSTokenProvider struct{}

func (RandomMSTokenProvider) Token(context.Context) (string, error) {
	return RandomMSToken(), nil
}

// StaticMSTokenProvider returns a fixed token.
type StaticMSTokenProvider string

func (s StaticMSTokenProvider) Token(context.Context) (string, error) {
	return string(s), nil
}

// RandomMSToken returns a 107-character msToken placeholder.
func RandomMSToken() string {
	buf := make([]byte, 107)
	if _, err := rand.Read(buf); err != nil {
		for i := range buf {
			buf[i] = byte(time.Now().UnixNano() >> (i % 8))
		}
	}
	for i := range buf {
		buf[i] = msTokenAlphabet[int(buf[i])%len(msTokenAlphabet)]
	}
	return string(buf)
}

type tokenCache struct {
	mu    sync.Mutex
	value string
	at    time.Time
}

func (c *tokenCache) get(ttl time.Duration) string {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.value != "" && time.Since(c.at) < ttl {
		return c.value
	}
	return ""
}

func (c *tokenCache) set(value string) {
	c.mu.Lock()
	c.value = value
	c.at = time.Now()
	c.mu.Unlock()
}

// peek returns the cached value even when it is past its TTL.  mssdk uses the
// previous token in the renewal query string.
func (c *tokenCache) peek() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.value
}

func (c *tokenCache) reset() {
	c.mu.Lock()
	c.value = ""
	c.at = time.Time{}
	c.mu.Unlock()
}

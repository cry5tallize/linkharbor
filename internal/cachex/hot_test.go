package cachex

import (
	"testing"
	"time"
)

func TestGetAndHasRejectExpiredEntriesBeforeJanitor(t *testing.T) {
	c := New(HotConfig[int, int]{Algorithm: FIFO, Capacity: 3, TTL: time.Hour})
	defer c.Close()
	c.SetWithTTL(1, 42, -time.Nanosecond)
	c.SetWithTTL(2, 43, -time.Nanosecond)
	if _, ok := c.Get(1); ok {
		t.Fatal("Get returned expired entry")
	}
	if c.Has(2) {
		t.Fatal("Has returned expired entry")
	}
	if c.Stats().Misses != 1 || c.Stats().Hits != 0 {
		t.Fatal("Has must not alter wrapper hit/miss counters", c.Stats())
	}
	c.Set(3, 44)
	if value, ok := c.Get(3); !ok || value != 44 {
		t.Fatal("valid entry lost")
	}
}

func TestFIFOReadingOldEntryDoesNotExtendRetention(t *testing.T) {
	c := New(HotConfig[int, int]{Algorithm: FIFO, Capacity: 2, TTL: time.Hour})
	defer c.Close()
	c.Set(1, 1)
	c.Set(2, 2)
	_, _ = c.Get(1)
	c.Set(3, 3)
	if c.Has(1) || !c.Has(2) || !c.Has(3) {
		t.Fatal("FIFO retention changed by reading")
	}
}

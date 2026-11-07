package cachex

import (
	"math"
	"time"

	"github.com/samber/hot"
	hotbase "github.com/samber/hot/pkg/base"
	"go.uber.org/atomic"
)

// HotConfig 缓存配置。
type HotConfig[K comparable, V any] struct {
	Algorithm Algorithm
	Capacity  int
	TTL       time.Duration
	// OnEvict 淘汰回调，可选。回调在淘汰发生时同步执行，应保持轻量。
	OnEvict OnEvictFunc[K, V]
}

// HotCachex 基于 samber/hot 的本地内存缓存实现。
type HotCachex[K comparable, V any] struct {
	cache *hot.HotCache[K, V]
	stats atomicStats
}

type atomicStats struct {
	hits      atomic.Int64
	misses    atomic.Int64
	evictions atomic.Int64
}

// New 创建一个 HotCachex 实例。
func New[K comparable, V any](cfg HotConfig[K, V]) *HotCachex[K, V] {
	if cfg.Algorithm == "" {
		cfg.Algorithm = LRU
	}
	if cfg.Capacity <= 0 {
		cfg.Capacity = 1000
	}

	hc := &HotCachex[K, V]{}

	builder := hot.NewHotCache[K, V](cfg.Algorithm, cfg.Capacity).
		WithTTL(cfg.TTL).
		WithJanitor()

	if cfg.OnEvict != nil {
		onEvict := cfg.OnEvict
		builder = builder.WithEvictionCallback(func(reason hotbase.EvictionReason, k K, v V) {
			hc.stats.evictions.Add(1)
			onEvict(k, v, fromHotEvictionReason(reason))
		})
	} else {
		builder = builder.WithEvictionCallback(func(_ hotbase.EvictionReason, _ K, _ V) {
			hc.stats.evictions.Add(1)
		})
	}

	hc.cache = builder.Build()
	return hc
}

// NewDefault 使用 LRU + 默认容量创建缓存，适用于简单场景。
func NewDefault[K comparable, V any](ttl time.Duration, capacity int) *HotCachex[K, V] {
	return New(HotConfig[K, V]{
		Algorithm: LRU,
		Capacity:  capacity,
		TTL:       ttl,
	})
}

// NewDefaultWithAlgorithm 使用 Algorithm + 默认容量创建缓存，适用于简单场景。
func NewDefaultWithAlgorithm[K comparable, V any](al Algorithm, ttl time.Duration, capacity int) *HotCachex[K, V] {
	return New(HotConfig[K, V]{
		Algorithm: al,
		Capacity:  capacity,
		TTL:       ttl,
	})
}

// Get 读取缓存。命中时递增 hits，未命中时递增 misses。
func (c *HotCachex[K, V]) Get(key K) (V, bool) {
	// hot.Peek deliberately ignores expiry. Get checks TTL; no loaders are
	// configured by this wrapper, so misses remain local and side-effect free.
	v, ok, _ := c.cache.Get(key)
	if ok {
		c.stats.hits.Add(1)
	} else {
		c.stats.misses.Add(1)
	}

	return v, ok
}

// Set 写入缓存，使用配置中默认的 TTL。
func (c *HotCachex[K, V]) Set(key K, value V) {
	c.cache.Set(key, value)
}

// SetWithTTL 写入缓存，使用指定的 TTL。
func (c *HotCachex[K, V]) SetWithTTL(key K, value V, ttl time.Duration) {
	c.cache.SetWithTTL(key, value, ttl)
}

// Delete 删除指定 key，返回是否确实删除了条目。
func (c *HotCachex[K, V]) Delete(key K) bool {
	return c.cache.Delete(key)
}

// Purge 清空全部缓存。
func (c *HotCachex[K, V]) Purge() {
	c.cache.Purge()
}

// Len 返回当前缓存条目数。
func (c *HotCachex[K, V]) Len() int {
	return c.cache.Len()
}

// Has 检查 key 是否存在且未过期。
func (c *HotCachex[K, V]) Has(key K) bool {
	_, ok, _ := c.cache.Get(key)
	return ok
}

// Stats 返回缓存运行时统计的快照。
func (c *HotCachex[K, V]) Stats() Stats {
	hits := c.stats.hits.Load()
	misses := c.stats.misses.Load()
	evictions := c.stats.evictions.Load()
	total := hits + misses

	var hitRate float64
	if total > 0 {
		hitRate = float64(hits) / float64(total)
		hitRate = math.Round(hitRate*10000) / 10000
	}

	return Stats{
		Hits:      hits,
		Misses:    misses,
		Evictions: evictions,
		Size:      c.Len(),
		HitRate:   hitRate,
	}
}

// Close 停止后台 Janitor，释放 goroutine 资源。
func (c *HotCachex[K, V]) Close() error {
	c.cache.StopJanitor()
	return nil
}

func fromHotEvictionReason(r hotbase.EvictionReason) EvictionReason {
	switch r {
	case hotbase.EvictionReasonCapacity:
		return EvictionReasonCapacity
	case hotbase.EvictionReasonTTL:
		return EvictionReasonTTL
	case hotbase.EvictionReasonManual:
		return EvictionReasonManual
	case hotbase.EvictionReasonStale:
		return EvictionReasonStale
	default:
		return EvictionReason(r)
	}
}

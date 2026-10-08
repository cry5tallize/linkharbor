// Package cachex 提供通用本地缓存抽象，基于 samber/hot。
//
// 设计目标：
//  1. 泛型接口 Cachex[K, V]，预留多实现扩展（本地内存、Redis、多级组合）。
//  2. HotCachex 基于 samber/hot，支持可配置淘汰算法、TTL、Janitor。
//  3. 内置命中率/淘汰计数等可观测性指标。
//
// 使用示例：
//
//	cache := cachex.New(cachex.Config[string, User]{
//	    Algorithm: cachex.LRU,
//	    Capacity:  1000,
//	    TTL:       5 * time.Minute,
//	})
//	v, ok := cache.Get("key")
//	cache.Set("key", user)
//	stats := cache.Stats()
package cachex

import (
	"time"

	"github.com/samber/hot"
)

// Algorithm 淘汰策略，直接复用 samber/hot 的类型。
type Algorithm = hot.EvictionAlgorithm

const (
	LRU      = hot.LRU
	LFU      = hot.LFU
	TinyLFU  = hot.TinyLFU
	WTinyLFU = hot.WTinyLFU
	TwoQueue = hot.TwoQueue
	ARC      = hot.ARC
	FIFO     = hot.FIFO
	SIEVE    = hot.SIEVE
)

// EvictionReason 淘汰原因，与 hot 内部对应值保持一致。
type EvictionReason string

const (
	EvictionReasonCapacity EvictionReason = "capacity"
	EvictionReasonTTL      EvictionReason = "ttl"
	EvictionReasonManual   EvictionReason = "manual"
	EvictionReasonStale    EvictionReason = "stale"
)

// OnEvictFunc 淘汰回调，可用于日志记录或自定义指标上报。
type OnEvictFunc[K comparable, V any] func(key K, value V, reason EvictionReason)

// Stats 缓存运行时统计。
type Stats struct {
	Hits      int64   `json:"hits"`
	Misses    int64   `json:"misses"`
	Evictions int64   `json:"evictions"`
	Size      int     `json:"size"`
	HitRate   float64 `json:"hit_rate"`
}

// Cachex 通用泛型缓存接口。
//
// 留白：后续可扩展 RedisCachex、MultiLevelCachex 等实现。
type Cachex[K comparable, V any] interface {
	Get(key K) (V, bool)
	Set(key K, value V)
	SetWithTTL(key K, value V, ttl time.Duration)
	Delete(key K) bool
	Purge()
	Len() int
	Has(key K) bool
	Stats() Stats
	Close() error
}

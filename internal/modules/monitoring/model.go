// Package monitoring owns bounded, process-local diagnostic history.
package monitoring

import (
	"database/sql"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/search"
	"github.com/cry5tallize/xhs_spider_desktop/internal/modules/userspace"
)

type Database struct {
	Reader sql.DBStats `json:"reader"`
	Writer sql.DBStats `json:"writer"`
}

type Business struct {
	Search   search.CacheMetrics    `json:"search"`
	Users    userspace.CacheMetrics `json:"users"`
	Database Database               `json:"database"`
}

type RuntimePoint struct {
	HeapBytes         uint64  `json:"heap_bytes"`
	HeapFreeBytes     uint64  `json:"heap_free_bytes"`
	HeapUnusedBytes   uint64  `json:"heap_unused_bytes"`
	HeapReleasedBytes uint64  `json:"heap_released_bytes"`
	HeapObjects       uint64  `json:"heap_objects"`
	StackBytes        uint64  `json:"stack_bytes"`
	MetadataBytes     uint64  `json:"metadata_bytes"`
	MappedBytes       uint64  `json:"mapped_bytes"`
	AllocatedBytes    uint64  `json:"allocated_bytes"`
	FreedBytes        uint64  `json:"freed_bytes"`
	AllocatedObjects  uint64  `json:"allocated_objects"`
	FreedObjects      uint64  `json:"freed_objects"`
	HeapGoalBytes     uint64  `json:"heap_goal_bytes"`
	GOGC              uint64  `json:"gogc"`
	MemoryLimitBytes  *uint64 `json:"memory_limit_bytes"`
	GCTotal           uint64  `json:"gc_total"`
	GCAutomatic       uint64  `json:"gc_automatic"`
	GCForced          uint64  `json:"gc_forced"`
	GCCPUSeconds      float64 `json:"gc_cpu_seconds"`
	GCAssistSeconds   float64 `json:"gc_assist_seconds"`
	CPUSeconds        float64 `json:"cpu_seconds"`
	MutexWaitSeconds  float64 `json:"mutex_wait_seconds"`
	Goroutines        uint64  `json:"goroutines"`
	GOMAXPROCS        uint64  `json:"gomaxprocs"`
}

type Interval struct {
	Valid            bool     `json:"valid"`
	DurationMS       int64    `json:"duration_ms"`
	AllocatedBytes   uint64   `json:"allocated_bytes"`
	GCCycles         uint64   `json:"gc_cycles"`
	GCCPUSeconds     float64  `json:"gc_cpu_seconds"`
	CPUSeconds       float64  `json:"cpu_seconds"`
	MutexWaitSeconds float64  `json:"mutex_wait_seconds"`
	GCPauseSamples   uint64   `json:"gc_pause_samples"`
	GCPauseP50MS     *float64 `json:"gc_pause_p50_ms"`
	GCPauseP95MS     *float64 `json:"gc_pause_p95_ms"`
	GCPauseP99MS     *float64 `json:"gc_pause_p99_ms"`
	SchedulerSamples uint64   `json:"scheduler_samples"`
	SchedulerP95MS   *float64 `json:"scheduler_p95_ms"`
	SchedulerP99MS   *float64 `json:"scheduler_p99_ms"`
}

type Snapshot struct {
	Sequence      uint64       `json:"sequence"`
	SampledAtMS   int64        `json:"sampled_at_ms"`
	ElapsedMS     int64        `json:"elapsed_ms"`
	Runtime       RuntimePoint `json:"runtime"`
	Interval      Interval     `json:"interval"`
	Business      Business     `json:"business"`
	BusinessError string       `json:"business_error"`
	CollectionMS  float64      `json:"collection_ms"`
	MissedSamples uint64       `json:"missed_samples"`
}

// Trend deliberately excludes bulky business snapshots from chart responses.
// Min/max preserve short-lived spikes in minute-resolution history.
type Trend struct {
	Sequence      uint64   `json:"sequence"`
	SampledAtMS   int64    `json:"sampled_at_ms"`
	ElapsedMS     int64    `json:"elapsed_ms"`
	HeapBytes     uint64   `json:"heap_bytes"`
	HeapMinBytes  uint64   `json:"heap_min_bytes"`
	HeapMaxBytes  uint64   `json:"heap_max_bytes"`
	Goroutines    uint64   `json:"goroutines"`
	GoroutinesMin uint64   `json:"goroutines_min"`
	GoroutinesMax uint64   `json:"goroutines_max"`
	Samples       uint64   `json:"samples"`
	Interval      Interval `json:"interval"`
}

type Query struct {
	RangeMinutes  int    `json:"range_minutes"`
	AfterSequence uint64 `json:"after_sequence"`
	InstanceID    string `json:"instance_id"`
}

type View struct {
	InstanceID        string    `json:"instance_id"`
	GoVersion         string    `json:"go_version"`
	IntervalMS        int64     `json:"interval_ms"`
	ResolutionMS      int64     `json:"resolution_ms"`
	RawRetentionMS    int64     `json:"raw_retention_ms"`
	MinuteRetentionMS int64     `json:"minute_retention_ms"`
	RawPoints         int       `json:"raw_points"`
	MinutePoints      int       `json:"minute_points"`
	Unsupported       []string  `json:"unsupported"`
	Latest            Snapshot  `json:"latest"`
	Previous          *Snapshot `json:"previous"`
	History           []Trend   `json:"history"`
}

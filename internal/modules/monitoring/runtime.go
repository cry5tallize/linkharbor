package monitoring

import (
	"math"
	"runtime/metrics"
)

// Fixed exponential buckets: <=1us, <=2us, ..., <=1073s, overflow.
// Bounds are implicit, so no per-point slices, maps or infinite JSON values.
type histogram [32]uint64

func (h histogram) count() (n uint64) {
	for _, c := range h {
		n += c
	}
	return
}
func (h histogram) percentile(q float64) *float64 {
	n := h.count()
	if n == 0 {
		return nil
	}
	target := uint64(math.Ceil(float64(n) * q))
	var sum uint64
	for i, c := range h {
		sum += c
		if sum >= target {
			if i == len(h)-1 {
				return nil
			}
			v := math.Ldexp(0.001, i)
			return &v
		}
	}
	return nil
}

type runtimeReader struct {
	samples     []metrics.Sample
	index       map[string]int
	previous    map[string][]uint64
	unsupported []string
}

var metricNames = []string{
	"/memory/classes/heap/objects:bytes", "/memory/classes/heap/free:bytes",
	"/memory/classes/heap/unused:bytes", "/memory/classes/heap/released:bytes",
	"/memory/classes/heap/stacks:bytes", "/memory/classes/total:bytes",
	"/memory/classes/metadata/mcache/free:bytes", "/memory/classes/metadata/mcache/inuse:bytes",
	"/memory/classes/metadata/mspan/free:bytes", "/memory/classes/metadata/mspan/inuse:bytes",
	"/memory/classes/metadata/other:bytes", "/gc/heap/objects:objects",
	"/gc/heap/allocs:bytes", "/gc/heap/frees:bytes", "/gc/heap/allocs:objects", "/gc/heap/frees:objects",
	"/gc/heap/goal:bytes", "/gc/gogc:percent", "/gc/gomemlimit:bytes",
	"/gc/cycles/total:gc-cycles", "/gc/cycles/automatic:gc-cycles", "/gc/cycles/forced:gc-cycles",
	"/cpu/classes/gc/total:cpu-seconds", "/cpu/classes/gc/mark/assist:cpu-seconds", "/cpu/classes/total:cpu-seconds",
	"/sync/mutex/wait/total:seconds", "/sched/goroutines:goroutines", "/sched/gomaxprocs:threads",
	"/sched/pauses/total/gc:seconds", "/sched/latencies:seconds",
}

func newRuntimeReader() *runtimeReader {
	r := &runtimeReader{index: map[string]int{}, previous: map[string][]uint64{}, unsupported: []string{}}
	available := map[string]bool{}
	for _, d := range metrics.All() {
		available[d.Name] = true
	}
	for _, name := range metricNames {
		if !available[name] {
			r.unsupported = append(r.unsupported, name)
			continue
		}
		r.index[name] = len(r.samples)
		r.samples = append(r.samples, metrics.Sample{Name: name})
	}
	return r
}

func (r *runtimeReader) u(name string) uint64 {
	if i, ok := r.index[name]; ok && r.samples[i].Value.Kind() == metrics.KindUint64 {
		return r.samples[i].Value.Uint64()
	}
	return 0
}
func (r *runtimeReader) f(name string) float64 {
	if i, ok := r.index[name]; ok && r.samples[i].Value.Kind() == metrics.KindFloat64 {
		return r.samples[i].Value.Float64()
	}
	return 0
}
func (r *runtimeReader) deltaHistogram(name string) histogram {
	var out histogram
	i, ok := r.index[name]
	if !ok || r.samples[i].Value.Kind() != metrics.KindFloat64Histogram {
		return out
	}
	h := r.samples[i].Value.Float64Histogram()
	prev := r.previous[name]
	if len(prev) == len(h.Counts) {
		for j, count := range h.Counts {
			if count < prev[j] {
				continue
			}
			upper := h.Buckets[j+1]
			bucket := 31
			if upper <= 0 {
				bucket = 0
			} else if !math.IsInf(upper, 1) {
				bucket = max(0, min(31, int(math.Ceil(math.Log2(upper/1e-6)))))
			}
			out[bucket] += count - prev[j]
		}
	} else {
		prev = make([]uint64, len(h.Counts))
	}
	copy(prev, h.Counts)
	r.previous[name] = prev
	return out
}

func (r *runtimeReader) read() (RuntimePoint, histogram, histogram) {
	metrics.Read(r.samples)
	p := RuntimePoint{
		HeapBytes: r.u("/memory/classes/heap/objects:bytes"), HeapFreeBytes: r.u("/memory/classes/heap/free:bytes"),
		HeapUnusedBytes: r.u("/memory/classes/heap/unused:bytes"), HeapReleasedBytes: r.u("/memory/classes/heap/released:bytes"),
		StackBytes: r.u("/memory/classes/heap/stacks:bytes"), MappedBytes: r.u("/memory/classes/total:bytes"),
		HeapObjects: r.u("/gc/heap/objects:objects"), AllocatedBytes: r.u("/gc/heap/allocs:bytes"), FreedBytes: r.u("/gc/heap/frees:bytes"),
		AllocatedObjects: r.u("/gc/heap/allocs:objects"), FreedObjects: r.u("/gc/heap/frees:objects"), HeapGoalBytes: r.u("/gc/heap/goal:bytes"),
		GOGC: r.u("/gc/gogc:percent"), GCTotal: r.u("/gc/cycles/total:gc-cycles"), GCAutomatic: r.u("/gc/cycles/automatic:gc-cycles"), GCForced: r.u("/gc/cycles/forced:gc-cycles"),
		GCCPUSeconds: r.f("/cpu/classes/gc/total:cpu-seconds"), GCAssistSeconds: r.f("/cpu/classes/gc/mark/assist:cpu-seconds"), CPUSeconds: r.f("/cpu/classes/total:cpu-seconds"),
		MutexWaitSeconds: r.f("/sync/mutex/wait/total:seconds"), Goroutines: r.u("/sched/goroutines:goroutines"), GOMAXPROCS: r.u("/sched/gomaxprocs:threads"),
	}
	for _, name := range []string{"/memory/classes/metadata/mcache/free:bytes", "/memory/classes/metadata/mcache/inuse:bytes", "/memory/classes/metadata/mspan/free:bytes", "/memory/classes/metadata/mspan/inuse:bytes", "/memory/classes/metadata/other:bytes"} {
		p.MetadataBytes += r.u(name)
	}
	if limit := r.u("/gc/gomemlimit:bytes"); limit > 0 && limit < math.MaxInt64 {
		p.MemoryLimitBytes = &limit
	}
	return p, r.deltaHistogram("/sched/pauses/total/gc:seconds"), r.deltaHistogram("/sched/latencies:seconds")
}

func describeHistograms(i *Interval, gc, sched histogram) {
	i.GCPauseSamples = gc.count()
	i.GCPauseP50MS = gc.percentile(.50)
	i.GCPauseP95MS = gc.percentile(.95)
	i.GCPauseP99MS = gc.percentile(.99)
	i.SchedulerSamples = sched.count()
	i.SchedulerP95MS = sched.percentile(.95)
	i.SchedulerP99MS = sched.percentile(.99)
}

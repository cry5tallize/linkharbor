import { describe, expect, it } from 'vitest';
import { fixtureCacheSnapshot } from '@/test/fixtures';
import { monitoringFixture } from '@/test/monitoring-fixtures';
import {
  intervalHitRate,
  intervalRequests,
  mergeMonitoringView,
  milliseconds,
} from './monitoring-metrics';

describe('monitoring calculations', () => {
  it('uses count and duration deltas instead of differences between averages', () => {
    const current = structuredClone(fixtureCacheSnapshot);
    current.search.remote_requests += 3;
    current.search.remote_completed += 2;
    current.search.remote_failures += 1;
    current.search.remote_duration_ms += 600;
    const result = intervalRequests(current, fixtureCacheSnapshot, 5000)[0];
    expect(result).toEqual({ kind: 'search', rate: 0.6, failureRate: 50, averageMS: 300 });
    expect(intervalRequests(current, fixtureCacheSnapshot, 0)[0].rate).toBeNull();
    expect(intervalRequests(fixtureCacheSnapshot, current, 5000)[0].averageMS).toBeNull();
  });
  it('does not invent rates or delays for zero samples', () => {
    expect(intervalHitRate({ hits: 3, misses: 1 }, { hits: 1, misses: 1 }, 5000)).toBe('100.0%');
    expect(intervalHitRate({ hits: 0, misses: 0 }, { hits: 1, misses: 1 }, 5000)).toBe('—');
    expect(intervalHitRate({ hits: 1, misses: 1 }, { hits: 1, misses: 1 }, 5000)).toBe('—');
    expect(milliseconds(null)).toBe('—');
    expect(milliseconds(0)).toBe('0 ms');
  });
  it('replaces a partial minute and resets old points on process restart', () => {
    const previous = monitoringFixture();
    previous.resolution_ms = 60000;
    const point = {
      sequence: 1,
      sampled_at_ms: 1,
      elapsed_ms: 5000,
      heap_bytes: 100,
      heap_min_bytes: 100,
      heap_max_bytes: 100,
      goroutines: 10,
      goroutines_min: 10,
      goroutines_max: 10,
      samples: 1,
      interval: previous.latest.interval,
    };
    previous.history = [point];
    const next = structuredClone(previous);
    next.history = [{ ...point, sequence: 2, elapsed_ms: 10000, samples: 2 }];
    expect(mergeMonitoringView(previous, next, 360).history).toHaveLength(1);
    expect(mergeMonitoringView(previous, next, 360).history?.[0].samples).toBe(2);
    next.instance_id = 'restarted';
    next.history = [];
    expect(mergeMonitoringView(previous, next, 360).history).toEqual([]);
  });
});

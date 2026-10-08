import { expect, it } from 'vitest';
import { hitRate, occupancy } from './cache-metrics';
it('distinguishes no reads from zero hits and clamps capacity without inventing health thresholds', () => {
  expect(hitRate({ hits: 0, misses: 0, size: 0, evictions: 0, hit_rate: 0 })).toBe('暂无读取');
  expect(hitRate({ hits: 0, misses: 1, size: 0, evictions: 0, hit_rate: 0 })).toBe('0.0%');
  expect(occupancy(20, 10)).toBe(100);
  expect(occupancy(1, 0)).toBe(0);
  expect(occupancy(-1, 10)).toBe(0);
});

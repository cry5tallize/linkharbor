import type { CacheSnapshot } from '@/shared/contracts';
export const hitRate = (stats: CacheSnapshot['search']['pages']) =>
  stats.hits + stats.misses > 0
    ? ((100 * stats.hits) / (stats.hits + stats.misses)).toFixed(1) + '%'
    : '暂无读取';
export const occupancy = (size: number, capacity: number) =>
  capacity > 0 ? Math.min(100, Math.max(0, (100 * size) / capacity)) : 0;

import type { CacheSnapshot, MonitoringView } from '@/shared/contracts';

type Stats = { hits: number; misses: number };
export function intervalHitRate(current: Stats, previous: Stats | undefined, durationMS: number) {
  if (!previous || durationMS <= 0) return '—';
  const hits = current.hits - previous.hits;
  const misses = current.misses - previous.misses;
  return hits < 0 || misses < 0 || hits + misses === 0
    ? '—'
    : ((hits / (hits + misses)) * 100).toFixed(1) + '%';
}

function requests(data: CacheSnapshot) {
  return [
    {
      kind: 'search',
      requests: data.search.remote_requests,
      completed: data.search.remote_completed,
      failures: data.search.remote_failures,
      duration_ms: data.search.remote_duration_ms,
    },
    ...(data.users.requests || []),
  ];
}

export function intervalRequests(
  current: CacheSnapshot,
  previous: CacheSnapshot,
  durationMS: number,
) {
  const before = new Map(requests(previous).map((row) => [row.kind, row]));
  return requests(current).map((row) => {
    const p = before.get(row.kind);
    const count = p ? row.requests - p.requests : -1;
    const completed = p ? row.completed - p.completed : -1;
    const failures = p ? row.failures - p.failures : -1;
    const duration = p ? row.duration_ms - p.duration_ms : -1;
    const valid = durationMS > 0 && count >= 0 && completed >= 0 && failures >= 0 && duration >= 0;
    return {
      kind: row.kind,
      rate: valid ? count / (durationMS / 1000) : null,
      failureRate: valid && completed > 0 ? (failures / completed) * 100 : null,
      averageMS: valid && completed > 0 ? duration / completed : null,
    };
  });
}

// The unfinished minute is replaced, not appended. An instance change resets
// all old points even when sequence numbers happen to match after a restart.
export function mergeMonitoringView(
  previous: MonitoringView | undefined,
  next: MonitoringView,
  minutes: number,
): MonitoringView {
  if (
    !previous ||
    previous.instance_id !== next.instance_id ||
    previous.resolution_ms !== next.resolution_ms
  )
    return next;
  const points = new Map<number, NonNullable<MonitoringView['history']>[number]>();
  const cutoff = next.latest.elapsed_ms - minutes * 60000;
  for (const point of [...(previous.history || []), ...(next.history || [])]) {
    const key =
      next.resolution_ms === 60000 ? Math.floor(point.elapsed_ms / 60000) : point.sequence;
    if (point.elapsed_ms >= cutoff) points.set(key, point);
  }
  return {
    ...next,
    history: [...points.values()].sort((a, b) => a.sequence - b.sequence).slice(-1441),
  };
}

export const milliseconds = (value: number | null | undefined) =>
  value == null ? '—' : value.toLocaleString('zh-CN', { maximumFractionDigits: 3 }) + ' ms';

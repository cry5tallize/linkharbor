import { useSyncExternalStore } from 'react';
import type { DownloadProgress, DownloadMetricsSnapshot } from '@/shared/contracts';
import { DownloadState } from '@/shared/contracts';

const listeners = new Set<() => void>();
let snapshot = { tasks: new Map<string, DownloadProgress>(), connected: false };
let structure = 0;
const emptyMetrics = () => ({
  speed: 0,
  transferred: 0,
  running: 0,
  queued: 0,
  paused: 0,
  history: [] as number[],
  historyAtMS: [] as number[],
  sampledAtMS: 0,
  fresh: false,
  limited: false,
});
let metrics = emptyMetrics();
let rates = new Map<string, number>();
let metricsRevision = -1;
let freshnessTimer: ReturnType<typeof setTimeout> | undefined;
let historyTimer: ReturnType<typeof setTimeout> | undefined;
const notify = () => listeners.forEach((listener) => listener());
export const isActiveDownload = (state: DownloadState) =>
  [
    DownloadState.Queued,
    DownloadState.Resolving,
    DownloadState.Running,
    DownloadState.WaitingRetry,
  ].includes(state);
export const isOngoingDownload = (state: DownloadState) =>
  isActiveDownload(state) || state === DownloadState.Paused || state === DownloadState.Interrupted;
export const isFinishedDownload = (state: DownloadState) =>
  [
    DownloadState.Succeeded,
    DownloadState.Partial,
    DownloadState.Failed,
    DownloadState.Canceled,
  ].includes(state);
const newer = (a: DownloadProgress, b: DownloadProgress) =>
  a.revision > b.revision ||
  (a.revision === b.revision &&
    a.updated_at_ms >= b.updated_at_ms &&
    a.transferred_bytes >= b.transferred_bytes);
function releaseTimers() {
  clearTimeout(freshnessTimer);
  clearTimeout(historyTimer);
  freshnessTimer = undefined;
  historyTimer = undefined;
}

// Metrics are backend snapshots. These one-shot deadlines only expire display data.
export const progressStore = {
  snapshot: () => snapshot,
  structure: () => structure,
  metrics: () => metrics,
  speed: (id: string) => (snapshot.connected && metrics.fresh ? rates.get(id) || 0 : 0),
  subscribe(listener: () => void) {
    listeners.add(listener);
    return () => {
      listeners.delete(listener);
    };
  },
  reset() {
    releaseTimers();
    snapshot = { tasks: new Map(), connected: false };
    rates = new Map();
    metrics = emptyMetrics();
    metricsRevision = -1;
    structure++;
    notify();
  },
  release() {
    this.reset();
  },
  setMetrics(value?: DownloadMetricsSnapshot | null) {
    if (!value || value.revision < metricsRevision) return;
    const now = Date.now();
    releaseTimers();
    metricsRevision = value.revision;
    const history = (value.history || [])
      .filter((p) => p.at_ms > now - Math.min(60000, value.window_ms) && p.at_ms <= now)
      .slice(-60);
    metrics = {
      speed: value.speed,
      transferred: value.transferred,
      running: value.running,
      queued: value.queued,
      paused: value.paused,
      history: history.map((p) => p.speed),
      historyAtMS: history.map((p) => p.at_ms),
      sampledAtMS: value.sampled_at_ms,
      fresh: value.expires_at_ms > now,
      limited: value.limited,
    };
    rates = new Map((value.rates || []).slice(0, 4096).map((r) => [r.id, r.speed]));
    if (!metrics.fresh) {
      metrics.speed = 0;
      rates.clear();
    } else
      freshnessTimer = setTimeout(
        () => {
          freshnessTimer = undefined;
          rates.clear();
          metrics = { ...metrics, speed: 0, fresh: false };
          notify();
        },
        Math.min(value.running > 0 ? 3000 : 60000, Math.max(0, value.expires_at_ms - now)),
      );
    const prune = () => {
      const at = Date.now();
      const indices = metrics.historyAtMS
        .map((time, index) => ({ time, index }))
        .filter((p) => p.time > at - 60000);
      metrics = {
        ...metrics,
        history: indices.map((p) => metrics.history[p.index]),
        historyAtMS: indices.map((p) => p.time),
      };
      historyTimer = indices.length
        ? setTimeout(prune, Math.max(1, indices[0].time + 60000 - at))
        : undefined;
      notify();
    };
    if (history.length)
      historyTimer = setTimeout(prune, Math.max(1, history[0].at_ms + 60000 - now));
    notify();
  },
  remove(ids: string[]) {
    const next = new Map(snapshot.tasks);
    for (const id of ids) {
      next.delete(id);
      rates.delete(id);
    }
    snapshot = { ...snapshot, tasks: next };
    structure++;
    notify();
  },
  merge(
    tasks: DownloadProgress[],
    connected = snapshot.connected,
    replaceActive = false,
    _at?: number,
  ) {
    void _at;
    const previous = snapshot.tasks;
    const connectionChanged = connected !== snapshot.connected;
    if (!tasks.length && !replaceActive && !connectionChanged) return;
    let next = previous;
    let addedFinished = false;
    let shape = false;
    if (replaceActive) {
      const ids = new Set(tasks.map((t) => t.id));
      for (const [id, task] of previous)
        if (isOngoingDownload(task.state) && !ids.has(id)) {
          if (next === previous) next = new Map(previous);
          next.delete(id);
          shape = true;
        }
    }
    for (const task of tasks) {
      const old = next.get(task.id);
      if (old && !newer(task, old)) continue;
      if (
        old &&
        old.revision === task.revision &&
        old.state === task.state &&
        old.current_bytes === task.current_bytes &&
        old.current_total === task.current_total &&
        old.transferred_bytes === task.transferred_bytes
      )
        continue;
      if (!old || old.state !== task.state) {
        shape = true;
        if (!isOngoingDownload(task.state)) addedFinished = true;
      }
      if (next === previous) next = new Map(previous);
      next.set(task.id, task);
    }
    if (next === previous && !connectionChanged) return;
    if (addedFinished && next.size > 128) {
      const finished = [...next.values()].filter((t) => !isOngoingDownload(t.state));
      if (finished.length > 128) {
        finished.sort((a, b) => b.updated_at_ms - a.updated_at_ms);
        for (let i = 128; i < finished.length; i++) {
          next.delete(finished[i].id);
          rates.delete(finished[i].id);
        }
      }
    }
    if (next.size > 4096) {
      const oldest = [...next.values()].sort(
        (a, b) =>
          Number(b.state === DownloadState.Running) - Number(a.state === DownloadState.Running) ||
          b.updated_at_ms - a.updated_at_ms,
      );
      for (const task of oldest.slice(4096)) {
        next.delete(task.id);
        rates.delete(task.id);
      }
    }
    snapshot = { tasks: next, connected };
    if (shape) structure++;
    if (!connected) {
      clearTimeout(freshnessTimer);
      rates.clear();
      metrics = { ...metrics, speed: 0, fresh: false };
    }
    notify();
  },
};
export const useDownloadProgress = () =>
  useSyncExternalStore(progressStore.subscribe, progressStore.snapshot);
export const useDownloadConnection = () =>
  useSyncExternalStore(progressStore.subscribe, () => progressStore.snapshot().connected);
export const useDownloadStructure = () =>
  useSyncExternalStore(progressStore.subscribe, progressStore.structure);
export const useDownloadMetrics = () =>
  useSyncExternalStore(progressStore.subscribe, progressStore.metrics);
export const useTaskSpeed = (id: string) =>
  useSyncExternalStore(progressStore.subscribe, () => progressStore.speed(id));
function mergeProgress<T extends DownloadProgress>(task: T, current?: DownloadProgress): T {
  if (!current || current === task || !newer(current, task)) return task;
  return { ...task, ...current };
}
export const useTaskProgress = <T extends DownloadProgress>(task: T) => {
  const current = useSyncExternalStore(progressStore.subscribe, () =>
    progressStore.snapshot().tasks.get(task.id),
  );
  return mergeProgress(task, current);
};
export const overlayProgress = <T extends DownloadProgress>(
  task: T,
  live: Map<string, DownloadProgress>,
) => mergeProgress(task, live.get(task.id));

import { useSyncExternalStore } from 'react';
import type { DownloadTask } from '@/shared/contracts';
import { DownloadState } from '@/shared/contracts';

const listeners = new Set<() => void>();
type Sample = { at: number; bytes: number };
const samples = new Map<string, Sample[]>();
let snapshot = { tasks: new Map<string, DownloadTask>(), connected: false };
let structure = 0;
let metrics = {
  speed: 0,
  transferred: 0,
  running: 0,
  queued: 0,
  paused: 0,
  history: [] as number[],
};
let speeds = new Map<string, number>();
let transferred = 0;
let lastTick = -Infinity;
export const isActiveDownload = (state: DownloadState) =>
  [
    DownloadState.Queued,
    DownloadState.Resolving,
    DownloadState.Running,
    DownloadState.WaitingRetry,
  ].includes(state);
const notify = () => listeners.forEach((listener) => listener());
export const isOngoingDownload = (state: DownloadState) =>
  isActiveDownload(state) || state === DownloadState.Paused || state === DownloadState.Interrupted;
export const isFinishedDownload = (state: DownloadState) =>
  [
    DownloadState.Succeeded,
    DownloadState.Partial,
    DownloadState.Failed,
    DownloadState.Canceled,
  ].includes(state);
const newer = (a: DownloadTask, b: DownloadTask) =>
  a.revision > b.revision ||
  (a.revision === b.revision &&
    a.updated_at_ms >= b.updated_at_ms &&
    a.transferred_bytes >= b.transferred_bytes);

export const progressStore = {
  snapshot: () => snapshot,
  structure: () => structure,
  metrics: () => metrics,
  speed: (id: string) => speeds.get(id) || 0,
  subscribe: (listener: () => void) => {
    listeners.add(listener);
    return () => {
      listeners.delete(listener);
    };
  },
  reset() {
    samples.clear();
    speeds = new Map();
    transferred = 0;
    lastTick = -Infinity;
    snapshot = { tasks: new Map(), connected: false };
    metrics = { speed: 0, transferred: 0, running: 0, queued: 0, paused: 0, history: [] };
    structure++;
    notify();
  },
  merge(
    tasks: DownloadTask[],
    connected = snapshot.connected,
    replaceActive = false,
    at = performance.now(),
  ) {
    const next = new Map(snapshot.tasks);
    const connectionChanged = connected !== snapshot.connected;
    let changed = connectionChanged;
    let shapeChanged = false;
    if (replaceActive) {
      const ids = new Set(tasks.map((task) => task.id));
      for (const [id, task] of next)
        if (isActiveDownload(task.state) && !ids.has(id)) {
          next.delete(id);
          samples.delete(id);
          shapeChanged = true;
          changed = true;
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
      if (!old || old.state !== task.state) shapeChanged = true;
      const points = samples.get(task.id) || [];
      // A new stream, resume or resync starts a fresh speed baseline.
      if (!old || old.state !== task.state || !snapshot.connected) points.length = 0;
      points.push({ at, bytes: task.transferred_bytes });
      while (points.length > 2 && points[1].at < at - 3000) points.shift();
      samples.set(task.id, points);
      if (old) transferred += Math.max(0, task.transferred_bytes - old.transferred_bytes);
      next.set(task.id, task);
      changed = true;
    }
    const finished = [...next.values()]
      .filter((task) => !isActiveDownload(task.state) && task.state !== DownloadState.Paused)
      .sort((a, b) => b.updated_at_ms - a.updated_at_ms);
    for (const task of finished.slice(128)) {
      next.delete(task.id);
      samples.delete(task.id);
    }
    if (!changed) return;
    snapshot = { tasks: next, connected };
    if (shapeChanged) structure++;
    if (shapeChanged || connectionChanged || at - lastTick >= 500) this.tick(at, false);
    notify();
  },
  tick(at = performance.now(), addHistory = true) {
    lastTick = at;
    const next = new Map<string, number>();
    let running = 0,
      queued = 0,
      paused = 0;
    for (const task of snapshot.tasks.values()) {
      if (task.state === DownloadState.Running) running++;
      else if (
        [DownloadState.Queued, DownloadState.Resolving, DownloadState.WaitingRetry].includes(
          task.state,
        )
      )
        queued++;
      else if (task.state === DownloadState.Paused) paused++;
      const points = samples.get(task.id) || [];
      while (points.length > 2 && points[1].at < at - 3000) points.shift();
      const first = points[0],
        last = points.at(-1);
      const seconds = first ? (at - first.at) / 1000 : 0;
      const speed =
        snapshot.connected &&
        task.state === DownloadState.Running &&
        first &&
        last &&
        at - last.at < 3000 &&
        seconds >= 0.2
          ? Math.max(0, (last.bytes - first.bytes) / seconds)
          : 0;
      next.set(task.id, speed);
    }
    speeds = next;
    const speed = [...next.values()].reduce((sum, value) => sum + value, 0);
    metrics = {
      ...metrics,
      speed,
      transferred,
      running,
      queued,
      paused,
      history:
        addHistory && snapshot.connected ? [...metrics.history, speed].slice(-60) : metrics.history,
    };
    if (addHistory) notify();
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
export const useTaskProgress = (task: DownloadTask) => {
  const current = useSyncExternalStore(progressStore.subscribe, () =>
    progressStore.snapshot().tasks.get(task.id),
  );
  return current && newer(current, task) ? current : task;
};
export const overlayProgress = (task: DownloadTask, live: Map<string, DownloadTask>) => {
  const current = live.get(task.id);
  return current && newer(current, task) ? current : task;
};

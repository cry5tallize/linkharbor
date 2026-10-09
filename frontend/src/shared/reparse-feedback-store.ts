import { useSyncExternalStore } from 'react';
type Entry = {
  key: string;
  total: number;
  jobs: string[];
  rejected: number;
  error: string;
  deadline: number;
};
let entries: Entry[] = [];
const listeners = new Set<() => void>();
const errorListeners = new Set<(error: string) => void>();
const notify = () => listeners.forEach((fn) => fn());
export const reparseFeedback = {
  reportError(error: string) {
    errorListeners.forEach((fn) => fn(error));
  },
  subscribeErrors(fn: (error: string) => void) {
    errorListeners.add(fn);
    return () => {
      errorListeners.delete(fn);
    };
  },
  begin(key: string, total: number) {
    if (entries.some((e) => e.key === key)) return;
    if (entries.length >= 8) throw new Error('重解析反馈任务较多，请等待当前任务完成');
    entries = [
      ...entries,
      { key, total, jobs: [], rejected: 0, error: '', deadline: Date.now() + 10 * 60 * 1000 },
    ];
    notify();
  },
  accepted(key: string, jobs: string[], rejected: number) {
    entries = entries.map((e) =>
      e.key === key
        ? {
            ...e,
            jobs: [...new Set(jobs)],
            rejected: jobs.length ? rejected : Math.max(rejected, e.total),
          }
        : e,
    );
    notify();
  },
  failed(key: string, error: string) {
    entries = entries.map((e) => (e.key === key ? { ...e, error } : e));
    notify();
  },
  finish(key: string) {
    entries = entries.filter((e) => e.key !== key);
    notify();
  },
  clear() {
    entries = [];
    notify();
  },
  snapshot: () => entries,
  subscribe(fn: () => void) {
    listeners.add(fn);
    return () => {
      listeners.delete(fn);
    };
  },
};
export const useReparseFeedback = () =>
  useSyncExternalStore(reparseFeedback.subscribe, reparseFeedback.snapshot);

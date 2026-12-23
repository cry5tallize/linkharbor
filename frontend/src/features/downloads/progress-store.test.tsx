import { act, render } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { DownloadState, type DownloadTask, type DownloadMetricsSnapshot } from '@/shared/contracts';
import { progressStore, useTaskProgress, useDownloadStructure } from './progress-store';

function task(id: string, bytes = 0, revision = 1): DownloadTask {
  return {
    id,
    state: DownloadState.Running,
    transferred_bytes: bytes,
    current_bytes: bytes,
    current_total: 10000,
    updated_at_ms: bytes,
    revision,
  } as DownloadTask;
}
beforeEach(() => progressStore.reset());
afterEach(() => {
  progressStore.release();
  vi.useRealTimers();
});
describe('download progress subscriptions and speed', () => {
  it('notifies only the changed ID and channel, including expiry and removal', () => {
    vi.useFakeTimers();
    const now = Date.now();
    progressStore.merge([task('a'), task('b')], true);
    const row = vi.fn(),
      other = vi.fn(),
      rate = vi.fn(),
      structure = vi.fn();
    const off = [
      progressStore.subscribeTask('a', row),
      progressStore.subscribeTask('b', other),
      progressStore.subscribeSpeed('a', rate),
      progressStore.subscribeStructure(structure),
    ];
    try {
      progressStore.merge([task('a', 100)]);
      expect(row).toHaveBeenCalledTimes(1);
      expect(other).not.toHaveBeenCalled();
      expect(rate).not.toHaveBeenCalled();
      expect(structure).not.toHaveBeenCalled();
      progressStore.setMetrics({
        revision: 1,
        sampled_at_ms: now,
        expires_at_ms: now + 3000,
        window_ms: 60000,
        running: 1,
        queued: 0,
        paused: 0,
        limited: false,
        transferred: 100,
        rates: [{ id: 'a', speed: 100 }],
        speed: 100,
        history: [],
      });
      expect(rate).toHaveBeenCalledTimes(1);
      vi.advanceTimersByTime(3000);
      expect(rate).toHaveBeenCalledTimes(2);
      expect(row).toHaveBeenCalledTimes(1);
      progressStore.remove(['a']);
      progressStore.remove(['a']);
      expect(structure).toHaveBeenCalledTimes(1);
      expect(row).toHaveBeenCalledTimes(2);
      expect(other).not.toHaveBeenCalled();
    } finally {
      off.forEach((unsubscribe) => unsubscribe());
    }
  });
  it('shares unchanged maps and keeps replacement and eviction snapshots immutable', () => {
    const live = task('live', 30, 2);
    progressStore.merge([live], true);
    const before = progressStore.snapshot();
    progressStore.merge([], true);
    progressStore.merge([live, task('live', 1, 1)], true);
    expect(progressStore.snapshot()).toBe(before);
    progressStore.merge([], false);
    expect(progressStore.snapshot().tasks).toBe(before.tasks);
    expect(progressStore.snapshot().connected).toBe(false);
    progressStore.merge([], true, true);
    expect(progressStore.snapshot().tasks.size).toBe(0);
    expect(before.tasks.get('live')).toBe(live);
    progressStore.merge(
      Array.from({ length: 129 }, (_, i) => ({
        ...task(String(i), i),
        state: DownloadState.Succeeded,
      })),
    );
    expect(progressStore.snapshot().tasks.size).toBe(128);
    expect(progressStore.snapshot().tasks.has('0')).toBe(false);
  });
  it('updates only the affected task without rerendering the list membership or another row', () => {
    const a = task('a'),
      b = task('b');
    progressStore.merge([a, b], true, false, 0);
    const renders = { a: 0, b: 0, list: 0 };
    function Row({ task }: { task: DownloadTask }) {
      useTaskProgress(task);
      renders[task.id as 'a' | 'b']++;
      return null;
    }
    function Membership() {
      useDownloadStructure();
      renders.list++;
      return null;
    }
    render(
      <>
        <Membership />
        <Row task={a} />
        <Row task={b} />
      </>,
    );
    const initial = { ...renders };
    act(() => progressStore.merge([task('a', 1000)], true, false, 1000));
    expect(renders.a).toBe(initial.a + 1);
    expect(renders.b).toBe(initial.b);
    expect(renders.list).toBe(initial.list);
  });
  it('only displays backend rates and expires deadlines without collecting data', () => {
    vi.useFakeTimers();
    const now = Date.now();
    progressStore.merge([task('a', 5000)], true);
    progressStore.merge([task('a', 7000)], true);
    expect(progressStore.speed('a')).toBe(0);
    expect(progressStore.metrics().history).toEqual([]);
    progressStore.setMetrics({
      revision: 1,
      sampled_at_ms: now,
      expires_at_ms: now + 3000,
      window_ms: 60000,
      speed: 1000,
      transferred: 2000,
      running: 1,
      queued: 0,
      paused: 0,
      limited: false,
      rates: [{ id: 'a', speed: 1000 }],
      history: [{ at_ms: now - 1000, speed: 1000 }],
    } as DownloadMetricsSnapshot);
    expect(progressStore.speed('a')).toBe(1000);
    vi.advanceTimersByTime(3000);
    expect(progressStore.speed('a')).toBe(0);
    expect(progressStore.metrics().history).toEqual([1000]);
    vi.advanceTimersByTime(57000);
    expect(progressStore.metrics().history).toEqual([]);
    progressStore.release();
    expect(vi.getTimerCount()).toBe(0);
    expect(progressStore.snapshot().tasks.size).toBe(0);
  });
  it('rejects older snapshots with the same revision and regressed bytes', () => {
    progressStore.merge([task('a', 3000)], true, false, 0);
    progressStore.merge([task('a', 1000)], true, false, 1000);
    expect(progressStore.snapshot().tasks.get('a')?.transferred_bytes).toBe(3000);
  });
});

import { act, render } from '@testing-library/react';
import { beforeEach, describe, expect, it } from 'vitest';
import { DownloadState, type DownloadTask } from '@/shared/contracts';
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
describe('download progress subscriptions and speed', () => {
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
  it('sums concurrent network rates and excludes history reuse from new transfer bytes', () => {
    progressStore.merge([task('a', 5000), task('b', 8000)], true, false, 0);
    progressStore.merge([task('a', 6000), task('b', 10000)], true, false, 1000);
    progressStore.tick(1000);
    expect(progressStore.speed('a')).toBe(1000);
    expect(progressStore.speed('b')).toBe(2000);
    expect(progressStore.metrics().speed).toBe(3000);
    expect(progressStore.metrics().transferred).toBe(3000);
    progressStore.merge(
      [{ ...task('reuse', 0), state: DownloadState.Succeeded, completed_bytes: 1000000 }],
      true,
      false,
      1000,
    );
    expect(progressStore.metrics().transferred).toBe(3000);
  });
  it('clears paused, disconnected and stale rates without negative spikes on a new file', () => {
    progressStore.merge([task('a')], true, false, 0);
    progressStore.merge([task('a', 1000)], true, false, 1000);
    progressStore.merge([{ ...task('a', 2000, 2), current_bytes: 0 }], true, false, 2000);
    expect(progressStore.speed('a')).toBe(1000);
    progressStore.tick(6000);
    expect(progressStore.speed('a')).toBe(0);
    progressStore.merge(
      [{ ...task('a', 2000, 3), state: DownloadState.Paused }],
      true,
      false,
      6000,
    );
    expect(progressStore.speed('a')).toBe(0);
    progressStore.merge([{ ...task('a', 3000, 4) }], true, false, 7000);
    expect(progressStore.speed('a')).toBe(0);
    progressStore.merge([task('a', 4000, 4)], true, false, 8000);
    expect(progressStore.speed('a')).toBe(1000);
    progressStore.merge([], false, false, 8000);
    expect(progressStore.speed('a')).toBe(0);
  });
  it('rejects older snapshots with the same revision and regressed bytes', () => {
    progressStore.merge([task('a', 3000)], true, false, 0);
    progressStore.merge([task('a', 1000)], true, false, 1000);
    expect(progressStore.snapshot().tasks.get('a')?.transferred_bytes).toBe(3000);
  });
});

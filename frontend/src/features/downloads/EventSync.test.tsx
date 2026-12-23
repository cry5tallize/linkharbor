import { act, render, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { beforeEach, expect, it, vi } from 'vitest';
import { DownloadState, type DownloadEventBatch, type DownloadTask } from '@/shared/contracts';
import { DownloadEventSync } from './EventSync';
import { getDownloadActive, getDownloadChanges, subscribeDownloads } from './api';
import { progressStore } from './progress-store';
import { scheduleDownloadRefresh } from './refresh';

vi.mock('./api', () => ({
  getDownloadActive: vi.fn(),
  getDownloadChanges: vi.fn(),
  subscribeDownloads: vi.fn(),
}));
beforeEach(() => progressStore.reset());
it('keeps byte events out of query refreshes and refreshes only after a result transition', async () => {
  const task = {
    id: 'task',
    state: DownloadState.Running,
    successful_items: 0,
    skipped_items: 0,
    failed_items: 0,
    transferred_bytes: 0,
    current_bytes: 0,
    updated_at_ms: 0,
    revision: 1,
  } as DownloadTask;
  let emit!: (batch: DownloadEventBatch) => void;
  vi.mocked(subscribeDownloads).mockImplementation((listener) => {
    emit = listener;
    return () => undefined;
  });
  vi.mocked(getDownloadActive).mockResolvedValue({ run_id: 'run', sequence: 0, tasks: [task] });
  vi.mocked(getDownloadChanges).mockResolvedValue({
    run_id: 'run',
    sequence: 0,
    needs_resync: false,
    batches: [],
  });
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const refresh = vi.spyOn(client, 'invalidateQueries');
  render(
    <QueryClientProvider client={client}>
      <DownloadEventSync />
    </QueryClientProvider>,
  );
  await waitFor(() => expect(progressStore.snapshot().connected).toBe(true));
  await act(async () => {
    await Promise.resolve();
  });
  refresh.mockClear();
  act(() =>
    emit({
      schema_version: 2,
      run_id: 'run',
      sequence: 1,
      emitted_at_ms: 1000,
      needs_resync: false,
      changes: [{ ...task, current_bytes: 1024, transferred_bytes: 1024, updated_at_ms: 1000 }],
    }),
  );
  expect(progressStore.snapshot().tasks.get('task')?.current_bytes).toBe(1024);
  expect(refresh).not.toHaveBeenCalled();
  client.setQueryData(['download-task', task.id], {
    ...task,
    title: '保留标题',
    config: { original: true },
  });
  scheduleDownloadRefresh(client);
  act(() =>
    emit({
      schema_version: 2,
      run_id: 'run',
      sequence: 2,
      emitted_at_ms: 1500,
      needs_resync: false,
      changes: [{ ...task, state: DownloadState.Paused, revision: 2, updated_at_ms: 1500 }],
    }),
  );
  await waitFor(() => expect(refresh).toHaveBeenCalledWith({ queryKey: ['downloads'] }));
  expect(
    refresh.mock.calls.filter(([filter]) => filter?.queryKey?.[0] === 'downloads'),
  ).toHaveLength(1);
  expect(refresh).not.toHaveBeenCalledWith({ queryKey: ['library'] });
  expect(refresh).not.toHaveBeenCalledWith({ queryKey: ['notes'] });
  expect(client.getQueryData(['download-task', task.id])).toMatchObject({
    title: '保留标题',
    config: { original: true },
    state: DownloadState.Paused,
  });
  refresh.mockClear();
  act(() =>
    emit({
      schema_version: 2,
      run_id: 'run',
      sequence: 3,
      emitted_at_ms: 2000,
      needs_resync: false,
      changes: [
        {
          ...task,
          state: DownloadState.Succeeded,
          successful_items: 1,
          revision: 3,
          updated_at_ms: 2000,
          transferred_bytes: 1024,
        },
      ],
    }),
  );
  await waitFor(() => expect(refresh).toHaveBeenCalledWith({ queryKey: ['downloads'] }));
  expect(refresh).not.toHaveBeenCalledWith({ queryKey: ['download-history'] });
  expect(refresh).toHaveBeenCalledWith({ queryKey: ['notes'] });
  expect(refresh).toHaveBeenCalledWith({ queryKey: ['library'] });
  expect(refresh).toHaveBeenCalledWith({ queryKey: ['download-items', 'task'] });
});

it('immediately replaces an over-budget replay with a fresh worker snapshot', async () => {
  vi.mocked(subscribeDownloads).mockReturnValue(() => undefined);
  vi.mocked(getDownloadActive)
    .mockReset()
    .mockResolvedValueOnce({ run_id: 'run', sequence: 1, tasks: [] })
    .mockResolvedValue({ run_id: 'run', sequence: 20, tasks: [] });
  vi.mocked(getDownloadChanges)
    .mockReset()
    .mockResolvedValueOnce({ run_id: 'run', sequence: 19, needs_resync: true, batches: [] })
    .mockResolvedValue({ run_id: 'run', sequence: 20, needs_resync: false, batches: [] });
  render(
    <QueryClientProvider client={new QueryClient()}>
      <DownloadEventSync />
    </QueryClientProvider>,
  );
  await waitFor(() => expect(getDownloadChanges).toHaveBeenCalledTimes(2));
  expect(getDownloadChanges).toHaveBeenLastCalledWith(
    { run_id: 'run', sequence: 20 },
    expect.any(AbortSignal),
  );
  expect(getDownloadActive).toHaveBeenCalledTimes(2);
});

it('recovers a dropped batch without replaying the resync marker over the new snapshot', async () => {
  let emit!: (batch: DownloadEventBatch) => void;
  vi.mocked(subscribeDownloads).mockImplementation((listener) => {
    emit = listener;
    return () => undefined;
  });
  const task = {
    id: 'a',
    state: DownloadState.Running,
    revision: 4,
    current_bytes: 100,
  } as DownloadTask;
  vi.mocked(getDownloadActive)
    .mockReset()
    .mockResolvedValueOnce({ run_id: 'run', sequence: 0, tasks: [] })
    .mockResolvedValue({ run_id: 'run', sequence: 4, tasks: [task] });
  vi.mocked(getDownloadChanges)
    .mockReset()
    .mockImplementation(async ({ sequence }) => ({
      run_id: 'run',
      sequence,
      needs_resync: false,
      batches: [],
    }));
  const client = new QueryClient();
  render(
    <QueryClientProvider client={client}>
      <DownloadEventSync />
    </QueryClientProvider>,
  );
  await waitFor(() => expect(getDownloadChanges).toHaveBeenCalledTimes(1));
  const marker = {
    run_id: 'run',
    schema_version: 2,
    sequence: 4,
    emitted_at_ms: 100,
    needs_resync: true,
    changes: [],
  };
  await act(async () => emit(marker));
  await waitFor(() => expect(progressStore.snapshot().tasks.get('a')?.current_bytes).toBe(100));
  await act(async () => {
    emit(marker);
    emit({
      ...marker,
      sequence: 5,
      needs_resync: false,
      changes: [{ ...task, revision: 5, current_bytes: 200 }],
    });
  });
  expect(getDownloadActive).toHaveBeenCalledTimes(2);
  expect(progressStore.snapshot().tasks.get('a')?.current_bytes).toBe(200);
  client.setQueryData(['download-task', 'a'], task);
  client.setQueryData(['download-task', 'other'], { id: 'other' });
  act(() => emit({ ...marker, sequence: 6, needs_resync: false, removed: ['a'] }));
  expect(progressStore.snapshot().tasks.has('a')).toBe(false);
  await waitFor(() => expect(client.getQueryData(['download-task', 'a'])).toBeUndefined());
  expect(client.getQueryData(['download-task', 'other'])).toBeDefined();
  expect(getDownloadActive).toHaveBeenCalledTimes(2);
});

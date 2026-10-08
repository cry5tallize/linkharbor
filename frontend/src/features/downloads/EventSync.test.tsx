import { act, render, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { beforeEach, expect, it, vi } from 'vitest';
import { DownloadState, type DownloadEventBatch, type DownloadTask } from '@/shared/contracts';
import { DownloadEventSync } from './EventSync';
import { getDownloadActive, getDownloadChanges, subscribeDownloads } from './api';
import { progressStore } from './progress-store';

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
      schema_version: 1,
      run_id: 'run',
      sequence: 1,
      emitted_at_ms: 1000,
      needs_resync: false,
      changes: [{ ...task, current_bytes: 1024, transferred_bytes: 1024, updated_at_ms: 1000 }],
    }),
  );
  expect(progressStore.snapshot().tasks.get('task')?.current_bytes).toBe(1024);
  expect(refresh).not.toHaveBeenCalled();
  act(() =>
    emit({
      schema_version: 1,
      run_id: 'run',
      sequence: 2,
      emitted_at_ms: 2000,
      needs_resync: false,
      changes: [
        {
          ...task,
          state: DownloadState.Succeeded,
          successful_items: 1,
          revision: 2,
          updated_at_ms: 2000,
          transferred_bytes: 1024,
        },
      ],
    }),
  );
  await waitFor(() => expect(refresh).toHaveBeenCalledWith({ queryKey: ['downloads'] }));
  expect(refresh).not.toHaveBeenCalledWith({ queryKey: ['download-history'] });
  expect(refresh).toHaveBeenCalledWith({ queryKey: ['download-items', 'task'] });
});

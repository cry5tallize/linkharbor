import { useEffect } from 'react';
import { useQueryClient } from '@tanstack/react-query';
import {
  DownloadState,
  type DownloadEventBatch,
  type DownloadProgress,
  type DownloadTask,
} from '@/shared/contracts';
import { getDownloadActive, getDownloadChanges, subscribeDownloads } from './api';
import { overlayProgress, progressStore } from './progress-store';
import { cancelDownloadRefresh, forgetDownloads, scheduleDownloadRefresh } from './refresh';

// Mounted once at application root. Routes consume the store, never SDK events.
export function DownloadEventSync() {
  const client = useQueryClient();
  useEffect(() => {
    const controller = new AbortController();
    let run = '',
      sequence = 0,
      ready = false,
      busy = false,
      force = false;
    let pending: DownloadEventBatch[] = [];
    const mergeChanges = (tasks: DownloadProgress[]) => {
      const old = progressStore.snapshot().tasks;
      progressStore.merge(tasks, true);
      const merged = progressStore.snapshot().tasks;
      for (const task of tasks) {
        const previous = old.get(task.id);
        if (merged.has(task.id) && merged.get(task.id) !== task) continue;
        const stateChanged = previous?.state !== task.state;
        const saved = task.successful_items + task.skipped_items;
        const mediaChanged =
          (previous?.successful_items ?? 0) !== task.successful_items ||
          (previous?.skipped_items ?? 0) !== task.skipped_items ||
          (saved > 0 &&
            (previous?.finished_at_ms !== task.finished_at_ms ||
              previous?.started_at_ms !== task.started_at_ms));
        if (!stateChanged && !mediaChanged && previous?.failed_items === task.failed_items)
          continue;
        const refresh = scheduleDownloadRefresh(client);
        refresh.items.add(task.id);
        if (mediaChanged || stateChanged) refresh.previews.add(task.id);
        refresh.library ||= mediaChanged;
        refresh.notes ||=
          stateChanged &&
          (task.state === DownloadState.Succeeded || previous?.state === DownloadState.Succeeded);
        client.setQueryData<DownloadTask>(['download-task', task.id], (detail) =>
          detail ? overlayProgress(detail, merged) : undefined,
        );
      }
    };
    const apply = (batch: DownloadEventBatch) => {
      if (batch.run_id === run && batch.sequence <= sequence) return true;
      if (batch.run_id !== run || batch.needs_resync) {
        force = true;
        return false;
      }
      if (batch.sequence !== sequence + 1) return false;
      mergeChanges(batch.changes ?? []);
      if (batch.removed?.length) forgetDownloads(client, batch.removed);
      progressStore.setMetrics(batch.metrics);
      sequence = batch.sequence;
      return true;
    };
    const sync = async (retryResync = true): Promise<void> => {
      if (busy || controller.signal.aborted) return;
      busy = true;
      try {
        if (!ready || force) {
          const recovering = !!run;
          // The next checkpoint covers all batches already received. Only
          // buffer events arriving while the snapshot request is in flight.
          pending = [];
          const current = await getDownloadActive(controller.signal);
          if (controller.signal.aborted) return;
          run = current.run_id;
          sequence = current.sequence;
          ready = true;
          force = false;
          progressStore.reset();
          progressStore.merge(current.tasks ?? [], true, true);
          progressStore.setMetrics(current.metrics);
          void client.invalidateQueries({ queryKey: ['downloads'] });
          void client.invalidateQueries({ queryKey: ['workspace'] });
          if (recovering) {
            cancelDownloadRefresh(client);
            for (const key of [
              'notes',
              'library',
              'download-task',
              'download-items',
              'download-preview-result',
            ])
              void client.invalidateQueries({ queryKey: [key] });
          }
        }
        const changes = await getDownloadChanges({ run_id: run, sequence }, controller.signal);
        if (controller.signal.aborted) return;
        if (changes.needs_resync) {
          force = true;
          ready = false;
          return;
        }
        for (const batch of changes.batches ?? [])
          if (!apply(batch)) {
            force = true;
            break;
          }
        progressStore.setMetrics(changes.metrics);
        progressStore.merge([], true);
        const buffered = pending.sort((a, b) => a.sequence - b.sequence);
        pending = [];
        for (const batch of buffered)
          if (!apply(batch)) {
            pending.push(batch);
            break;
          }
      } catch {
        if (!controller.signal.aborted) progressStore.merge([], false);
      } finally {
        busy = false;
        // A budget overflow has no partial replay. Recover immediately once;
        // sustained overflow falls back to the regular checkpoint interval.
        if (force && retryResync && !controller.signal.aborted) void sync(false);
      }
    };
    const off = subscribeDownloads((batch) => {
      if (controller.signal.aborted) return;
      if (!ready || busy || !apply(batch)) {
        if (pending.length >= 128) {
          pending = [];
          force = true;
        }
        pending.push(batch);
        void sync();
      }
    });
    void sync();
    // Repairs a missing last event even if no later event exposes the gap.
    const timer = setInterval(() => {
      void sync();
    }, 5000);
    return () => {
      controller.abort();
      clearInterval(timer);
      cancelDownloadRefresh(client);
      off();
      progressStore.release();
    };
  }, [client]);
  return null;
}

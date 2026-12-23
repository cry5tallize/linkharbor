import type { QueryClient } from '@tanstack/react-query';

// A command and its event share one refresh window, including replayed events.
type Refresh = {
  timer: ReturnType<typeof setTimeout>;
  items: Set<string>;
  previews: Set<string>;
  notes: boolean;
  library: boolean;
};
const pending = new WeakMap<QueryClient, Refresh>();

export function cancelDownloadRefresh(client: QueryClient) {
  clearTimeout(pending.get(client)?.timer);
  pending.delete(client);
}

export function scheduleDownloadRefresh(client: QueryClient): Refresh {
  const current = pending.get(client);
  if (current) return current;
  const refresh: Refresh = {
    items: new Set(),
    previews: new Set(),
    notes: false,
    library: false,
    timer: setTimeout(() => {
      pending.delete(client);
      void client.invalidateQueries({ queryKey: ['downloads'] });
      void client.invalidateQueries({ queryKey: ['workspace'] });
      if (refresh.notes) void client.invalidateQueries({ queryKey: ['notes'] });
      if (refresh.library) void client.invalidateQueries({ queryKey: ['library'] });
      for (const id of refresh.items)
        void client.invalidateQueries({ queryKey: ['download-items', id] });
      for (const id of refresh.previews)
        void client.invalidateQueries({ queryKey: ['download-preview-result', id] });
    }, 300),
  };
  pending.set(client, refresh);
  return refresh;
}

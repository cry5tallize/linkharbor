type Scope = 'search' | 'posted' | 'collected';
let snapshot = { search: 0, posted: 0, collected: 0 };
const listeners = new Set<() => void>();
export const localCacheMetrics = {
  snapshot: () => snapshot,
  subscribe: (listener: () => void) => {
    listeners.add(listener);
    return () => {
      listeners.delete(listener);
    };
  },
  hit: (scope: Scope) => {
    snapshot = { ...snapshot, [scope]: snapshot[scope] + 1 };
    listeners.forEach((listener) => listener());
  },
};

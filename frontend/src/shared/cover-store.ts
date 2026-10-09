import { useSyncExternalStore } from 'react';
const listeners = new Set<() => void>();
const versions = new Map<string, number>();
let epoch = 0;
let sequence = 0;
export function touchCovers(id = '') {
  if (!id) {
    epoch++;
    versions.clear();
  } else {
    versions.set(id, ++sequence);
    if (versions.size > 4096) versions.delete(versions.keys().next().value!);
  }
  listeners.forEach((fn) => fn());
}
export function useCoverRevision(id: string) {
  return useSyncExternalStore(
    (fn) => {
      listeners.add(fn);
      return () => {
        listeners.delete(fn);
      };
    },
    () => epoch + ':' + (versions.get(id) || 0),
  );
}

import { useSyncExternalStore } from 'react';

type Entry = { key: string; pathname: string; search: string };
type Snapshot = { entries: Entry[]; index: number };
const listeners = new Set<() => void>();
let snapshot: Snapshot = { entries: [], index: -1 };
const emptySnapshot: Snapshot = { entries: [], index: -1 };
export function resetNavigationSession() {
  snapshot = emptySnapshot;
  listeners.forEach((listener) => listener());
}

export function recordNavigation(entry: Entry, type: 'POP' | 'PUSH' | 'REPLACE') {
  const current = snapshot.entries[snapshot.index];
  if (current?.key === entry.key) return;
  let entries = snapshot.entries;
  let index = snapshot.index;
  if (type === 'POP') {
    const found = entries.findIndex((item) => item.key === entry.key);
    if (found >= 0) index = found;
    else {
      entries = [entry];
      index = 0;
    }
  } else if (type === 'REPLACE' && index >= 0) {
    entries = entries.map((item, itemIndex) => (itemIndex === index ? entry : item));
  } else {
    entries = [...entries.slice(0, index + 1), entry];
    index = entries.length - 1;
    if (entries.length > 64) {
      entries = entries.slice(-64);
      index = entries.length - 1;
    }
  }
  snapshot = { entries, index };
  listeners.forEach((listener) => listener());
}

export function useNavigationSession() {
  return useSyncExternalStore(
    (listener) => {
      listeners.add(listener);
      return () => listeners.delete(listener);
    },
    () => snapshot,
    () => emptySnapshot,
  );
}

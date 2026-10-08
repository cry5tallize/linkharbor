import { useSyncExternalStore } from 'react';
import type { ModalFuncProps, App } from 'antd';
const listeners = new Set<() => void>();
const blockers = new Set<symbol>();
export function registerWindowBlocker() {
  const key = Symbol();
  blockers.add(key);
  listeners.forEach((f) => f());
  return () => {
    blockers.delete(key);
    listeners.forEach((f) => f());
  };
}
export function useWindowNavigationBlocked() {
  return useSyncExternalStore(
    (listener) => {
      listeners.add(listener);
      return () => {
        listeners.delete(listener);
      };
    },
    () => blockers.size > 0,
    () => false,
  );
}
export function confirmWithWindowGuard(
  modal: ReturnType<typeof App.useApp>['modal'],
  props: ModalFuncProps,
) {
  const release = registerWindowBlocker();
  try {
    return modal.confirm({
      ...props,
      afterClose: () => {
        release();
        props.afterClose?.();
      },
    });
  } catch (error) {
    release();
    throw error;
  }
}

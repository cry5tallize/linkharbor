const loaders: Record<string, () => Promise<unknown>> = {
  '/': () => import('./welcome/route'),
  '/settings': () => import('@/features/settings/route'),
  '/accounts': () => import('@/features/accounts/route'),
  '/parse': () => import('@/features/notes/parse-route'),
  '/search': () => import('@/features/search/route'),
  '/users': () => import('@/features/users/route'),
  '/parse/collections': () => import('@/features/parsing/result-route'),
  '/notes': () => import('@/features/notes/library-route'),
  '/notes/detail': () => import('@/features/notes/detail-route'),
  '/downloads': () => import('@/features/downloads/route'),
  '/library': () => import('@/features/library/route'),
};
const pending = new Map<string, Promise<unknown>>();
export function loadRoute(path: string) {
  let request = pending.get(path);
  if (!request) {
    request = loaders[path]();
    pending.set(path, request);
    void request.catch(() => pending.delete(path));
  }
  return request;
}
export function preloadRoute(path: string) {
  void loadRoute(path).catch(() => undefined);
}

import { createHashRouter } from 'react-router';
import { AppShell } from './shell/AppShell';
import { RouteErrorBoundary } from './RouteErrorBoundary';
import { loadRoute } from './route-preload';
import { LegacyHistoryRedirect } from '@/features/downloads/LegacyHistoryRedirect';

const lazyRoute = (path: string) => async () =>
  (await loadRoute(path)) as { Component: import('react').ComponentType };

export const router = createHashRouter([
  {
    Component: AppShell,
    ErrorBoundary: RouteErrorBoundary,
    children: [
      { index: true, lazy: lazyRoute('/') },
      { path: 'settings', lazy: lazyRoute('/settings') },
      { path: 'accounts', lazy: lazyRoute('/accounts') },
      { path: 'parse', lazy: lazyRoute('/parse') },
      { path: 'search', lazy: lazyRoute('/search') },
      { path: 'users', lazy: lazyRoute('/users') },
      { path: 'parse/collections/:id', lazy: lazyRoute('/parse/collections') },
      { path: 'notes', lazy: lazyRoute('/notes') },
      { path: 'notes/:id', lazy: lazyRoute('/notes/detail') },
      { path: 'downloads', lazy: lazyRoute('/downloads') },
      { path: 'library', lazy: lazyRoute('/library') },
      { path: 'history', Component: LegacyHistoryRedirect },
    ],
  },
]);

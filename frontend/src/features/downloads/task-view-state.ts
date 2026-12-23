import type { DownloadSummary } from '@/shared/contracts';
export type TaskLayout = 'list' | 'grid';
const sortKey = 'xhs-desktop.downloads.sort';
export function readTaskSort() {
  try {
    const value = localStorage.getItem(sortKey);
    if (value === 'newest' || value === 'oldest') return value;
  } catch {
    // Storage may be unavailable in the webview.
  }
  return 'smart';
}
export function saveTaskSort(value: string) {
  try {
    localStorage.setItem(sortKey, value);
  } catch {
    // The current view still uses the chosen order.
  }
}
export const downloadMetricsView: { collapsed?: boolean } = {};
const contexts = new Map<
  string,
  {
    selecting: boolean;
    selected: Map<string, DownloadSummary>;
    layout: TaskLayout;
    pageSize: number;
  }
>();
const pages = new Map<string, number>();
export function taskPage(scope: string) {
  return pages.get(scope) || 1;
}
export function rememberTaskPage(scope: string, page: number) {
  pages.delete(scope);
  pages.set(scope, page);
  if (pages.size > 16) pages.delete(pages.keys().next().value!);
}
export function taskViewState(key: string) {
  return (
    contexts.get(key) || {
      selecting: false,
      selected: new Map<string, DownloadSummary>(),
      layout: 'list' as TaskLayout,
      pageSize: 20,
    }
  );
}
export function saveTaskView(
  key: string,
  selecting: boolean,
  selected: Map<string, DownloadSummary>,
  layout: TaskLayout = 'list',
  pageSize = 20,
) {
  contexts.set(key, { selecting, selected, layout, pageSize });
}
export function resetTaskViews() {
  contexts.clear();
  pages.clear();
  downloadMetricsView.collapsed = undefined;
}

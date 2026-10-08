import type { DownloadTask } from '@/shared/contracts';
export type TaskLayout = 'list' | 'grid';
export const downloadMetricsView = { collapsed: false };
const contexts = new Map<
  string,
  { selecting: boolean; selected: Map<string, DownloadTask>; layout: TaskLayout; pageSize: number }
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
      selected: new Map<string, DownloadTask>(),
      layout: 'list' as TaskLayout,
      pageSize: 20,
    }
  );
}
export function saveTaskView(
  key: string,
  selecting: boolean,
  selected: Map<string, DownloadTask>,
  layout: TaskLayout = 'list',
  pageSize = 20,
) {
  contexts.set(key, { selecting, selected, layout, pageSize });
}
export function resetTaskViews() {
  contexts.clear();
  pages.clear();
  downloadMetricsView.collapsed = false;
}

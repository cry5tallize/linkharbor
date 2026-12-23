import {
  DownloadBatchAction as Action,
  DownloadGroup,
  DownloadState as State,
  type DownloadListInput,
} from '@/shared/contracts';
import { applyDownloadCommand, listDownloadTasks } from './api';

export const shortcuts = [
  {
    action: Action.ActionPause,
    label: '全部暂停',
    verb: '暂停',
    states: [State.Queued, State.Running, State.Resolving, State.WaitingRetry],
  },
  {
    action: Action.ActionResume,
    label: '全部恢复',
    verb: '恢复',
    states: [State.Paused, State.Interrupted],
  },
  {
    action: Action.ActionRetry,
    label: '重试失败任务',
    verb: '重试',
    states: [State.Failed, State.Partial],
  },
  {
    action: Action.ActionDelete,
    label: '清除已结束记录',
    verb: '清除',
    states: [State.Succeeded, State.Canceled],
  },
];
export type Shortcut = (typeof shortcuts)[number];

// Freeze the target IDs before confirmation. The chronological cursor stays
// stable when tasks change state, unlike offsets into the smart order.
export async function collectTargets(
  input: DownloadListInput,
  shortcut: Shortcut,
  signal: AbortSignal,
) {
  const cursor = { ...input, limit: 200, page: 0, sort: '', before_at_ms: 0, before_id: '' };
  if (!input.state && input.group === DownloadGroup.GroupAll) {
    cursor.group =
      shortcut.action === Action.ActionPause
        ? DownloadGroup.GroupActive
        : DownloadGroup.GroupAttention;
    if (shortcut.action === Action.ActionResume) cursor.group = DownloadGroup.GroupOngoing;
    if (shortcut.action === Action.ActionDelete) cursor.group = DownloadGroup.GroupEnded;
  }
  const ids = new Set<string>();
  for (;;) {
    const page = await listDownloadTasks(cursor, signal);
    for (const task of page.items ?? []) {
      if (shortcut.states.includes(task.state)) ids.add(task.id);
    }
    if (!page.has_more) return [...ids];
    if (!page.next_id || !page.next_at_ms || page.next_id === cursor.before_id)
      throw new Error('任务列表已变化，请刷新后重试');
    cursor.before_at_ms = page.next_at_ms;
    cursor.before_id = page.next_id;
  }
}

export async function executeTargets(
  action: Action,
  ids: string[],
  onSuccess: (ids: string[]) => void,
) {
  let done = 0;
  let reason = '';
  for (let i = 0; i < ids.length; i += 200) {
    try {
      const result = await applyDownloadCommand({
        action,
        request_id: crypto.randomUUID(),
        task_ids: ids.slice(i, i + 200),
        delete_files: false,
      });
      const items = result.items ?? [];
      const succeeded = items.filter((item) => !item.error).map((item) => item.id);
      done += succeeded.length;
      onSuccess(succeeded);
      reason ||= items.find((item) => item.error)?.error || '';
    } catch (error) {
      throw Object.assign(
        new Error('已完成 ' + done + '/' + ids.length + ' 条，操作中断：' + String(error)),
        { cause: error },
      );
    }
  }
  if (done !== ids.length)
    throw new Error(
      '已完成 ' + done + '/' + ids.length + ' 条：' + (reason || '部分任务未返回结果'),
    );
  return done;
}

import { DownloadBatchAction as Action, DownloadState as State } from '@/shared/contracts';
import { applyDownloadCommand } from './api';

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

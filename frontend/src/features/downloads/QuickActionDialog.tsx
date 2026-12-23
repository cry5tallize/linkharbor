import { App, Alert } from 'antd';
import { useMutation, useQuery } from '@tanstack/react-query';
import { DownloadBatchAction, type DownloadListInput } from '@/shared/contracts';
import { AppModal } from '@/shared/components/AppModal';
import { executeTargets, type Shortcut } from './quick-actions';
import { downloadActionTargets } from './api';
import { states } from './labels';

export function QuickActionDialog({
  shortcut,
  input,
  scopeLabel,
  onSuccess,
  onRefresh,
  onClose,
}: {
  shortcut: Shortcut;
  input: DownloadListInput;
  scopeLabel: string;
  onSuccess: (ids: string[]) => void;
  onRefresh: () => void;
  onClose: () => void;
}) {
  const { message } = App.useApp();
  const clearing = shortcut.action === DownloadBatchAction.ActionDelete;
  const targets = useQuery({
    queryKey: ['download-action-targets', input, shortcut.action],
    queryFn: ({ signal }) => downloadActionTargets(input, shortcut.action, signal),
    gcTime: 0,
    staleTime: Infinity,
    retry: false,
  });
  const ids = targets.data ?? [];
  const run = useMutation({
    mutationFn: () => executeTargets(shortcut.action, ids, onSuccess),
    onSuccess: (done) => {
      void message.success(
        '已' + shortcut.verb + ' ' + done + ' 条' + (clearing ? '记录' : '任务'),
      );
      onClose();
    },
    onSettled: onRefresh,
    retry: false,
  });
  const error = targets.error || run.error;
  return (
    <AppModal
      open
      title={shortcut.label}
      okText={shortcut.verb + ' ' + ids.length + ' 条'}
      okButtonProps={{ danger: clearing, disabled: !ids.length || !!error }}
      cancelText={error || !ids.length ? '关闭' : '取消'}
      confirmLoading={run.isPending}
      cancelButtonProps={{ disabled: run.isPending }}
      closable={!run.isPending}
      mask={{ closable: !run.isPending }}
      onCancel={() => !run.isPending && onClose()}
      onOk={() => run.mutate()}
    >
      <p>范围：{scopeLabel}（所有分页）</p>
      <p>仅处理：{shortcut.states.map((state) => states[state].label).join('、')}</p>
      {clearing && <p>只清除下载记录，保留本地文件和笔记库内容。</p>}
      {targets.isPending && <p role="status">正在统计符合条件的任务…</p>}
      {!error && !targets.isPending && !ids.length && <p>当前范围没有符合条件的任务。</p>}
      {error && <Alert type="warning" showIcon title={error.message} />}
    </AppModal>
  );
}

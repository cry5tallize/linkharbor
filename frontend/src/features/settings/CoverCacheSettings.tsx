import { Alert, App, Button, Space } from 'antd';
import { ClearOutlined, ReloadOutlined } from '@ant-design/icons';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { getNoteCoverStats, clearNoteCovers } from '@/shared/bridge';
import { confirmWithWindowGuard } from '@/shared/overlay-state';
import { formatBytes } from '@/features/notes/labels';
export function CoverCacheSettings() {
  const { message, modal } = App.useApp();
  const client = useQueryClient();
  const query = useQuery({
    queryKey: ['note-cover-stats'],
    queryFn: ({ signal }) => getNoteCoverStats(signal),
    staleTime: 30000,
    retry: false,
  });
  const clear = useMutation({
    mutationFn: () => clearNoteCovers([]),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: ['note-cover-stats'] });
      void client.invalidateQueries({ queryKey: ['workspace'] });
      void message.success('封面缓存已清空');
    },
    onError: (e: Error) => void message.error(e.message),
  });
  return (
    <>
      <div className="cover-cache-settings">
        <Space orientation="vertical" size={4}>
          <strong>本地笔记封面</strong>
          <span>
            {query.data
              ? query.data.count +
                ' 张 · ' +
                formatBytes(query.data.bytes) +
                (query.data.failed ? ' · ' + query.data.failed + ' 条缓存失败' : '')
              : '—'}
          </span>
        </Space>
        <Space>
          <Button
            icon={<ReloadOutlined />}
            aria-label="刷新封面缓存统计"
            onClick={() => void query.refetch()}
            loading={query.isFetching}
          />
          <Button
            icon={<ClearOutlined />}
            loading={clear.isPending}
            onClick={() =>
              confirmWithWindowGuard(modal, {
                title: '清空本地封面缓存？',
                content: '笔记、快照和已下载文件会保留。后续重新解析可以重新缓存封面。',
                okText: '清空',
                cancelText: '取消',
                onOk: () => clear.mutateAsync(),
              })
            }
          >
            清空封面
          </Button>
        </Space>
      </div>
      {query.isError && (
        <Alert type="warning" title="封面缓存统计读取失败" description={query.error.message} />
      )}
    </>
  );
}

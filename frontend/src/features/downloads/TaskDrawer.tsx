import { useState } from 'react';
import {
  Alert,
  App,
  Button,
  Descriptions,
  Drawer,
  Empty,
  Skeleton,
  Tag,
  Tabs,
  Typography,
} from 'antd';
import {
  EyeOutlined,
  FileOutlined,
  FolderOpenOutlined,
  PauseOutlined,
  CaretRightOutlined,
  ReloadOutlined,
} from '@ant-design/icons';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import {
  DownloadState,
  ItemState,
  SkipReason,
  MediaKind,
  type DownloadTask,
  type DownloadItem,
  type TaskPreview,
} from '@/shared/contracts';
import {
  getDownloadTask,
  getDownloadPreview,
  listDownloadItems,
  openDownloadDirectory,
  pauseDownload,
  resumeDownload,
  retryDownload,
} from './api';
import { states, itemLabels, mediaLabels } from './labels';
import { mergeProgress, useTaskProgress } from './progress-store';
import { SavedMedia } from './SavedMedia';
import { formatBytes, formatTime } from '@/features/notes/labels';
import { AuthorLink } from '@/shared/components/AuthorLink';
import { usePageFilters } from '@/shared/hooks/use-page-filters';

function Contents({ id, fileID }: { id: string; fileID?: string }) {
  const detail = useQuery({
    queryKey: ['download-task', id],
    queryFn: ({ signal }) => getDownloadTask(id, signal),
    staleTime: 0,
  });
  const items = useQuery({
    queryKey: ['download-items', id],
    queryFn: ({ signal }) => listDownloadItems(id, signal),
    staleTime: 0,
  });
  const preview = useQuery({
    queryKey: ['download-preview-result', id],
    queryFn: ({ signal }) => getDownloadPreview(id, signal),
  });
  if (detail.isPending || items.isPending) return <Skeleton active paragraph={{ rows: 8 }} />;
  if (detail.isError || items.isError)
    return (
      <Alert
        type="error"
        showIcon
        title="无法加载任务"
        description={detail.error?.message || items.error?.message}
        action={
          <Button
            icon={<ReloadOutlined />}
            onClick={() => {
              void detail.refetch();
              void items.refetch();
            }}
          >
            重试
          </Button>
        }
      />
    );
  return (
    <TaskContents
      task={detail.data}
      items={items.data || []}
      preview={preview.data}
      fileID={fileID}
    />
  );
}

function TaskContents({
  task: initialTask,
  items,
  preview,
  fileID,
}: {
  task: DownloadTask;
  items: DownloadItem[];
  preview?: TaskPreview;
  fileID?: string;
}) {
  const task = useTaskProgress(initialTask);
  const [tab, setTab] = useState('preview');
  const { update } = usePageFilters();
  const { message } = App.useApp();
  const client = useQueryClient();
  const command = useMutation({
    mutationFn: (kind: 'pause' | 'resume' | 'retry') =>
      ({ pause: pauseDownload, resume: resumeDownload, retry: retryDownload })[kind](task.id),
    onSuccess: (current) => {
      client.setQueryData<DownloadTask>(['download-task', current.id], (detail) =>
        detail ? mergeProgress(detail, current) : undefined,
      );
      void client.invalidateQueries({ queryKey: ['downloads'] });
      void client.invalidateQueries({ queryKey: ['download-items', current.id] });
    },
    onError: (error: Error) => void message.error(error.message),
  });
  const directory = useMutation({
    mutationFn: () => openDownloadDirectory(task.id),
    onError: (error: Error) => void message.error(error.message),
  });
  const pausable = [DownloadState.Queued, DownloadState.Running].includes(task.state);
  const resumable = [DownloadState.Paused, DownloadState.Interrupted].includes(task.state);
  const retryable = [DownloadState.Failed, DownloadState.Partial].includes(task.state);
  const kind = pausable ? 'pause' : resumable ? 'resume' : 'retry';
  const available = items.filter(
    (item) =>
      [ItemState.ItemSucceeded, ItemState.ItemSkipped].includes(item.state) &&
      item.result.relative_path,
  );
  return (
    <div className="task-preview-content">
      <header className="task-preview-heading">
        <div>
          <h2>{task.title || '无标题笔记'}</h2>
          <AuthorLink
            platform={task.platform}
            userID={task.author_id}
            name={task.author_name || task.author_id}
            accountID={task.account_id}
          />
        </div>
        <Tag color={states[task.state]?.color}>{states[task.state]?.label}</Tag>
      </header>
      <div className="task-preview-summary">
        <span>
          {available.length} / {task.planned_items} 个文件已保存
        </span>
        <span>{formatBytes(task.completed_bytes)}</span>
        {task.failed_items > 0 && (
          <span className="task-preview-failure">{task.failed_items} 个未完成</span>
        )}
      </div>
      {task.failure && (
        <Alert
          className="task-preview-alert"
          type="warning"
          showIcon
          title={task.failure.message}
        />
      )}
      <Tabs
        activeKey={tab}
        onChange={setTab}
        destroyOnHidden
        items={[
          {
            key: 'preview',
            label: '内容预览',
            children: <SavedMedia task={task} items={items} initialFileID={fileID} />,
          },
          {
            key: 'files',
            label: `文件明细 ${items.length}`,
            children: items.length ? (
              <div className="task-file-list" aria-label="下载文件明细">
                {items.map((item) => {
                  const canPreview =
                    available.some((file) => file.id === item.id) &&
                    [
                      MediaKind.MediaImage,
                      MediaKind.MediaVideo,
                      MediaKind.MediaMotion,
                      MediaKind.MediaText,
                    ].includes(item.kind);
                  const name = (item.result.relative_path || item.relative_path)
                    .split(/[\\/]/)
                    .at(-1);
                  return (
                    <div className="task-file-row" key={item.id}>
                      <FileOutlined aria-hidden="true" />
                      <div className="task-file-identity">
                        <strong title={name}>{name || mediaLabels[item.kind]}</strong>
                        <small>
                          {mediaLabels[item.kind]}
                          {item.result.skip_reason === SkipReason.SkipHistory
                            ? ' · 历史文件已验证'
                            : item.result.skip_reason === SkipReason.SkipFileExists
                              ? ' · 文件已存在，未验证资产'
                              : ''}
                        </small>
                        {item.failure && (
                          <span className="task-preview-failure">{item.failure.message}</span>
                        )}
                      </div>
                      <span
                        className={
                          item.state === ItemState.ItemFailed ? 'task-preview-failure' : ''
                        }
                      >
                        {itemLabels[item.state]}
                      </span>
                      <small>{formatBytes(item.result.bytes || item.expected_bytes)}</small>
                      <Button
                        type="text"
                        icon={<EyeOutlined />}
                        aria-label={'预览文件：' + item.id}
                        disabled={!canPreview}
                        onClick={() => {
                          update({ file: item.id });
                          setTab('preview');
                        }}
                      />
                    </div>
                  );
                })}
              </div>
            ) : (
              <Empty description="暂无下载明细" />
            ),
          },
          {
            key: 'info',
            label: '任务信息',
            children: (
              <Descriptions
                className="task-preview-info"
                size="small"
                column={{ xs: 1, sm: 2 }}
                items={[
                  { key: 'created', label: '创建时间', children: formatTime(task.created_at_ms) },
                  { key: 'finished', label: '完成时间', children: formatTime(task.finished_at_ms) },
                  {
                    key: 'items',
                    label: '文件结果',
                    children: `${task.successful_items} 成功 · ${task.skipped_items} 跳过 · ${task.failed_items} 失败`,
                  },
                  {
                    key: 'fulfilled',
                    label: '已验证覆盖',
                    children: `${task.fulfilled_items} / ${task.planned_items} 项`,
                  },
                  {
                    key: 'network',
                    label: '实际传输',
                    children: formatBytes(task.transferred_bytes),
                  },
                  {
                    key: 'duration',
                    label: '下载耗时',
                    children:
                      preview?.active_millis != null
                        ? Math.ceil(preview.active_millis / 1000) + ' 秒（不含暂停与排队）'
                        : '未记录',
                  },
                  {
                    key: 'root',
                    label: '输出位置',
                    span: 2,
                    children: (
                      <Typography.Text copyable>
                        {task.config.output.directory}\{task.relative_directory}
                      </Typography.Text>
                    ),
                  },
                ]}
              />
            ),
          },
        ]}
      />
      <footer className="task-preview-footer">
        <Button
          icon={<FolderOpenOutlined />}
          loading={directory.isPending}
          onClick={() => directory.mutate()}
        >
          打开文件夹
        </Button>
        {(pausable || resumable || retryable) && (
          <Button
            type={pausable ? 'default' : 'primary'}
            icon={
              pausable ? <PauseOutlined /> : resumable ? <CaretRightOutlined /> : <ReloadOutlined />
            }
            loading={command.isPending}
            onClick={() => command.mutate(kind)}
          >
            {pausable ? '暂停下载' : resumable ? '继续下载' : '重试未完成项'}
          </Button>
        )}
      </footer>
    </div>
  );
}

export function TaskDrawer({
  id,
  onClose,
  fileID,
}: {
  id: string | null;
  onClose: () => void;
  fileID?: string;
}) {
  return (
    <Drawer
      className="task-preview-drawer"
      title="下载预览"
      open={id !== null}
      onClose={onClose}
      size="min(1040px, 100vw)"
      destroyOnHidden
    >
      {id && <Contents key={id} id={id} fileID={fileID} />}
    </Drawer>
  );
}

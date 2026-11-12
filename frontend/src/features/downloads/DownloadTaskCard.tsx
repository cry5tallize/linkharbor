import type { ReactNode } from 'react';
import { Button, Progress } from 'antd';
import {
  EyeOutlined,
  PauseCircleOutlined,
  CheckCircleOutlined,
  ExclamationCircleOutlined,
  ClockCircleOutlined,
  DownloadOutlined,
} from '@ant-design/icons';
import { DownloadState, MediaKind, type DownloadTask } from '@/shared/contracts';
import { NoteCover } from '@/shared/components/NoteCover';
import { AuthorLink } from '@/shared/components/AuthorLink';
import { formatBytes, formatTime } from '@/features/notes/labels';
import { downloadMediaURL } from './api';
import { LocalVideoCover } from './LocalVideoCover';
import { useTaskProgress, useTaskSpeed, isFinishedDownload } from './progress-store';
import { states } from './labels';

export function DownloadTaskCard({
  task: initialTask,
  onOpen,
  actions,
  selection,
  selected,
  featured,
}: {
  task: DownloadTask;
  onOpen: (fileID?: string) => void;
  actions: ReactNode;
  selection?: ReactNode;
  selected?: boolean;
  featured?: boolean;
}) {
  const task = useTaskProgress(initialTask);
  const speed = useTaskSpeed(task.id);
  const running = task.state === DownloadState.Running;
  const completed = task.state === DownloadState.Succeeded;
  const finishedAt = task.finished_at_ms || task.started_at_ms || task.created_at_ms;
  const attention = [
    DownloadState.Failed,
    DownloadState.Partial,
    DownloadState.Interrupted,
  ].includes(task.state);
  const paused = task.state === DownloadState.Paused;
  const done = task.successful_items + task.skipped_items;
  const fraction =
    running && task.current_total ? Math.min(task.current_bytes / task.current_total, 0.99) : 0;
  const percent = task.planned_items
    ? Math.min(100, ((done + fraction) / task.planned_items) * 100)
    : 0;
  const preview = initialTask.preview;
  const image = preview?.files?.find((file) => file.kind === MediaKind.MediaImage);
  const video = preview?.files?.find((file) =>
    [MediaKind.MediaVideo, MediaKind.MediaMotion].includes(file.kind),
  );
  const icon = attention ? (
    <ExclamationCircleOutlined />
  ) : completed ? (
    <CheckCircleOutlined />
  ) : paused ? (
    <PauseCircleOutlined />
  ) : running ? (
    <DownloadOutlined />
  ) : (
    <ClockCircleOutlined />
  );
  const tone = attention ? 'attention' : completed ? 'done' : running ? 'running' : 'idle';
  const remaining =
    running && speed > 0 && task.current_total
      ? Math.ceil(Math.max(0, task.current_total - task.current_bytes) / speed)
      : 0;
  return (
    <article
      className={`download-task-card task-${tone}${featured ? ' is-featured' : ''}${selected ? ' is-selected' : ''}`}
      aria-label={'下载任务：' + (task.title || task.note_id)}
    >
      <div className="download-card-topline">
        <span className="download-card-status">
          {icon}
          {states[task.state]?.label || '未知'}
        </span>
        {isFinishedDownload(task.state) && (
          <time className="download-card-finished-at" title={formatTime(finishedAt)}>
            {new Date(finishedAt).toLocaleString('zh-CN', {
              month: '2-digit',
              day: '2-digit',
              hour: '2-digit',
              minute: '2-digit',
            })}
          </time>
        )}
      </div>
      {selection && <div className="download-card-selection">{selection}</div>}
      <div className="download-card-content">
        <button
          type="button"
          className="download-card-cover"
          aria-label={'预览下载内容：' + (task.title || task.note_id)}
          onClick={() => onOpen()}
        >
          {!image && video ? (
            <LocalVideoCover
              taskID={task.id}
              fileID={video.id}
              coverURL={preview?.cover_url || ''}
              title={task.title}
            />
          ) : (
            <NoteCover
              src={image ? downloadMediaURL(task.id, image.id, true) : preview?.cover_url || ''}
              title={task.title}
              noteID={image ? '' : task.note_id}
              version={task.snapshot_id}
            />
          )}
          <span className="download-cover-preview">
            <EyeOutlined aria-hidden="true" />
          </span>
        </button>
        <div className="download-card-identity">
          <button
            type="button"
            className="download-card-title"
            onClick={() => onOpen()}
            title={task.title}
          >
            {task.title || '无标题笔记'}
          </button>
          <AuthorLink
            platform={task.platform}
            userID={task.author_id}
            name={task.author_name || task.author_id}
            accountID={task.account_id}
          />
          <span className="download-card-file-count">
            {task.planned_items} 个文件{preview?.reused ? ' · ' + preview.reused + ' 项复用' : ''}
          </span>
          {featured && running && (
            <strong className="download-card-rate">
              {formatBytes(Math.round(speed))}
              <small>/s</small>
            </strong>
          )}
        </div>
      </div>
      {attention && (
        <p className="download-card-error">
          {task.failure?.message ||
            (task.state === DownloadState.Interrupted
              ? '下载已中断，可继续下载'
              : task.failed_items + ' 个文件未完成')}
        </p>
      )}
      <div className="download-card-progress">
        <div>
          <span>
            {completed
              ? '已保存 ' + formatBytes(task.completed_bytes)
              : `${done} / ${task.planned_items} 个文件`}
          </span>
          <strong>{task.planned_items ? Math.round(percent) + '%' : '—'}</strong>
        </div>
        <Progress
          percent={percent}
          showInfo={false}
          size="small"
          strokeColor={
            attention
              ? 'var(--ws-danger)'
              : completed
                ? 'var(--ws-success)'
                : running
                  ? 'var(--transfer-signal)'
                  : 'var(--ws-muted)'
          }
        />
        {running && (
          <small>
            {featured
              ? remaining
                ? '当前文件约剩 ' +
                  (remaining < 60 ? remaining + ' 秒' : Math.ceil(remaining / 60) + ' 分钟')
                : '正在传输'
              : formatBytes(Math.round(speed)) + '/s'}
          </small>
        )}
      </div>
      <div className="download-card-footer">
        <Button
          type="text"
          size="small"
          icon={<EyeOutlined />}
          onClick={() => onOpen()}
          aria-label={'查看下载内容：' + (task.title || task.note_id)}
          title="预览已保存内容"
        >
          <span className="download-card-preview-label">预览</span>
        </Button>
        <div className="download-card-actions">{actions}</div>
      </div>
    </article>
  );
}

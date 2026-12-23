import type { ReactNode } from 'react';
import { Button, Progress } from 'antd';
import {
  EyeOutlined,
  PauseCircleOutlined,
  CheckCircleOutlined,
  ExclamationCircleOutlined,
  ClockCircleOutlined,
  DownloadOutlined,
  StopOutlined,
} from '@ant-design/icons';
import { DownloadState, MediaKind, type DownloadSummary } from '@/shared/contracts';
import { NoteCover } from '@/shared/components/NoteCover';
import { AuthorLink } from '@/shared/components/AuthorLink';
import { formatBytes, formatTime } from '@/features/notes/labels';
import { downloadMediaURL } from './api';
import { LocalVideoCover } from './LocalVideoCover';
import { useTaskProgress, useTaskSpeed, isFinishedDownload } from './progress-store';
import { states } from './labels';

function queueLabel(position?: number) {
  if (position === -1) return '等待同一笔记的任务结束';
  if (position === 1) return '已到队首，等待空闲下载位';
  return position ? '前方还有 ' + (position - 1) + ' 个任务' : '正在确认排队位置';
}

export function DownloadTaskCard({
  task: initialTask,
  onOpen,
  actions,
  selection,
  selected,
  featured,
}: {
  task: DownloadSummary;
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
  const finishedAt = task.finished_at_ms;
  const canceled = task.state === DownloadState.Canceled;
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
  const saved =
    preview &&
    [
      preview.images && preview.images + ' 张图片',
      preview.videos && preview.videos + ' 个视频',
      preview.motions && preview.motions + ' 个实况',
      preview.texts && preview.texts + ' 份正文',
    ]
      .filter(Boolean)
      .join(' · ');
  const fileCount = done + ' / ' + task.planned_items + ' 个文件';
  const statusDetail = {
    [DownloadState.Queued]: queueLabel(initialTask.queue_position),
    [DownloadState.Resolving]: '正在准备下载内容',
    [DownloadState.WaitingRetry]: '等待自动重试',
    [DownloadState.Paused]: '恢复后继续下载',
    [DownloadState.Interrupted]: '可恢复下载',
    [DownloadState.Failed]: '可重试失败文件',
    [DownloadState.Partial]: '可重试失败文件',
    [DownloadState.Succeeded]: saved || '已完成 ' + done + ' 个文件',
    [DownloadState.Canceled]: done ? '已完成 ' + done + ' 个文件' : '未完成任何文件',
    [DownloadState.Running]: '',
    [DownloadState.Unknown]: '等待状态更新',
  }[task.state];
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
  ) : canceled ? (
    <StopOutlined />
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
        {isFinishedDownload(task.state) && !!finishedAt && (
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
              noteID={task.note_id}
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
          {featured && running && speed > 0 && (
            <strong className="download-card-rate">
              {formatBytes(Math.round(speed))}
              <small>/s</small>
            </strong>
          )}
        </div>
      </div>
      {attention && (
        <p className="download-card-error" title={task.failure?.message}>
          {task.failure?.message ||
            (task.state === DownloadState.Interrupted
              ? '上次下载未正常结束'
              : task.failed_items
                ? task.failed_items + ' 个文件未完成'
                : '下载未完成，请查看任务详情')}
        </p>
      )}
      <div className="download-card-progress">
        {running ? (
          <>
            <div>
              <span>{fileCount}</span>
              <strong>{task.planned_items ? Math.floor(percent) + '%' : '—'}</strong>
            </div>
            <Progress
              percent={percent}
              showInfo={false}
              size="small"
              strokeColor="var(--transfer-signal)"
            />
            <small>
              {speed > 0 ? !featured && formatBytes(Math.round(speed)) + '/s' : '等待速度采样'}
              {remaining > 0 && (
                <span>
                  当前文件约剩{' '}
                  {remaining < 60 ? remaining + ' 秒' : Math.ceil(remaining / 60) + ' 分钟'}
                </span>
              )}
            </small>
          </>
        ) : (
          <section className="download-card-summary">
            <strong>{statusDetail}</strong>
            <span>
              {completed || canceled
                ? task.completed_bytes
                  ? formatBytes(task.completed_bytes)
                  : ''
                : fileCount}
            </span>
          </section>
        )}
      </div>
      <div className="download-card-footer">
        <Button
          type="text"
          size="small"
          icon={<EyeOutlined />}
          onClick={() => onOpen()}
          aria-label={'查看下载内容：' + (task.title || task.note_id)}
          title={attention ? '查看失败原因和文件明细' : '预览已保存内容'}
        >
          <span className="download-card-preview-label">{attention ? '查看详情' : '预览'}</span>
        </Button>
        <div className="download-card-actions">{actions}</div>
      </div>
    </article>
  );
}

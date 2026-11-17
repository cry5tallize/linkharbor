import { useEffect, useState } from 'react';
import { App, Button, Tag } from 'antd';
import { SafeTooltip as Tooltip } from '@/shared/components/SafeTooltip';
import {
  CopyOutlined,
  ExportOutlined,
  FileTextOutlined,
  FolderOpenOutlined,
  LeftOutlined,
  PlayCircleFilled,
  RightOutlined,
  VideoCameraOutlined,
} from '@ant-design/icons';
import { useNavigate } from 'react-router';
import type { LibraryWork } from '@/shared/contracts';
import { AppModal } from '@/shared/components/AppModal';
import { UserAvatar } from '@/shared/components/UserAvatar';
import { copyText } from './clipboard';
import { MediaStage } from './MediaStage';
import { mediaSlides, slideMedia } from './media-slides';
import { LivePhotoToggle } from './LivePhotoToggle';
import { downloadMediaURL, openDownloadDirectory, openDownloadFile } from './api';
import {
  formatBytesValue,
  formatDateTime,
  isImageMedia,
  isMotionMedia,
  mediaAspectRatio,
  mediaDimensions,
  mediaKindLabel,
  platformLabel,
  workKindLabel,
  workMediaLabel,
} from './labels';

export function LibraryViewer({
  work,
  workIndex,
  workTotal,
  onClose,
  onPreviousWork,
  onNextWork,
  onOpenAuthor,
}: {
  work: LibraryWork;
  workIndex: number;
  workTotal: number;
  onClose: () => void;
  onPreviousWork: () => void;
  onNextWork: () => void;
  onOpenAuthor: () => void;
}) {
  const slides = mediaSlides(work.media ?? []);
  const media = slides.map((slide) => slide.media);
  const [variant, setVariant] = useState({ key: '', id: '' });
  const [selection, setSelection] = useState({ noteID: work.note_id, index: 0 });
  const { message } = App.useApp();
  const navigate = useNavigate();
  const mediaIndex = selection.noteID === work.note_id ? selection.index : 0;
  const safeIndex = media.length ? Math.min(Math.max(mediaIndex, 0), media.length - 1) : 0;
  const slide = slides[safeIndex];
  const current = slide
    ? slideMedia(slide, variant.key === work.note_id + ':' + slide.key ? variant.id : undefined)
    : undefined;

  useEffect(() => {
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.metaKey || event.ctrlKey) return;
      const target = event.target;
      if (
        target instanceof Element &&
        target.closest('input, textarea, select, .ant-select, video, .lh-player')
      )
        return;
      if (event.key === 'ArrowLeft' && event.altKey) {
        event.preventDefault();
        if (workIndex > 0) onPreviousWork();
        return;
      }
      if (event.key === 'ArrowRight' && event.altKey) {
        event.preventDefault();
        if (workIndex < workTotal - 1) onNextWork();
        return;
      }
      if (event.altKey) return;
      if (event.key === 'ArrowLeft' && mediaIndex > 0) {
        event.preventDefault();
        setSelection({ noteID: work.note_id, index: mediaIndex - 1 });
      }
      if (event.key === 'ArrowRight' && mediaIndex < media.length - 1) {
        event.preventDefault();
        setSelection({ noteID: work.note_id, index: mediaIndex + 1 });
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [mediaIndex, media.length, work.note_id, workIndex, workTotal, onNextWork, onPreviousWork]);

  if (!current) return null;
  const title = work.title || '未命名作品';
  const stageHeight = Math.min(window.innerHeight * 0.76, 760);
  const mediaRatio = mediaAspectRatio(current) ?? 16 / 9;
  const viewerWidth = Math.round(
    Math.min(window.innerWidth - 32, 1180, Math.max(640, 318 + stageHeight * mediaRatio)),
  );
  const open = async (action: () => Promise<void>, failure: string) => {
    try {
      await action();
    } catch (error) {
      void message.error((error as Error).message || failure);
    }
  };
  const copy = async () => {
    const copied = await copyText(current.absolute_path);
    if (copied) void message.success('已复制文件路径');
    else void message.error('当前环境无法复制文件路径');
  };
  return (
    <AppModal
      open
      title={null}
      footer={null}
      closable
      width={viewerWidth}
      className="library-viewer-modal"
      onCancel={onClose}
      destroyOnHidden
      styles={{ body: { padding: 0, overflow: 'hidden' } }}
    >
      <div className="library-viewer">
        <div className="library-viewer-stage" aria-label={'作品预览：' + title}>
          <MediaStage
            key={current.id}
            media={current}
            onNext={
              mediaIndex < media.length - 1
                ? () => setSelection({ noteID: work.note_id, index: mediaIndex + 1 })
                : workIndex < workTotal - 1
                  ? onNextWork
                  : undefined
            }
            nextLabel={mediaIndex < media.length - 1 ? '下一个媒体' : '下一个作品'}
            onOpenFallback={() =>
              void open(() => openDownloadFile(current.task_id, current.id), '无法打开文件')
            }
          />
          <LivePhotoToggle
            slide={slide}
            mediaID={current.id}
            onChange={(id) => setVariant({ key: work.note_id + ':' + slide.key, id })}
          />
          <nav className="library-viewer-nav" aria-label="媒体导航">
            <Tooltip title="上一个媒体" placement="right">
              <button
                type="button"
                className="library-viewer-nav-button"
                aria-label="上一个媒体"
                disabled={mediaIndex <= 0}
                onClick={() => setSelection({ noteID: work.note_id, index: mediaIndex - 1 })}
              >
                <LeftOutlined />
              </button>
            </Tooltip>
            <Tooltip title="下一个媒体" placement="left">
              <button
                type="button"
                className="library-viewer-nav-button"
                aria-label="下一个媒体"
                disabled={mediaIndex >= media.length - 1}
                onClick={() => setSelection({ noteID: work.note_id, index: mediaIndex + 1 })}
              >
                <RightOutlined />
              </button>
            </Tooltip>
          </nav>
          {media.length > 1 && (
            <nav className="library-viewer-thumbs" aria-label="本作品媒体">
              {media.map((item, index) => (
                <button
                  key={item.id}
                  type="button"
                  aria-label={mediaKindLabel(item.kind) + ' ' + (index + 1)}
                  aria-pressed={index === mediaIndex}
                  onClick={() => setSelection({ noteID: work.note_id, index })}
                >
                  {isImageMedia(item) ? (
                    <img
                      src={downloadMediaURL(item.task_id, item.id)}
                      alt=""
                      loading="lazy"
                      decoding="async"
                    />
                  ) : (
                    <span className="library-viewer-thumb-video">
                      {isMotionMedia(item) ? <PlayCircleFilled /> : <VideoCameraOutlined />}
                    </span>
                  )}
                </button>
              ))}
            </nav>
          )}
          <div className="library-viewer-stage-foot">
            <span>
              {mediaIndex + 1} / {media.length}
            </span>
            <span className="library-viewer-hint">← → 切换媒体 · Alt+←/→ 切换作品 · Esc 关闭</span>
          </div>
        </div>
        <aside className="library-viewer-info" aria-label="作品信息">
          <div className="library-viewer-info-body">
            <div className="library-viewer-heading">
              <div className="library-viewer-badges">
                <Tag variant="filled">{workKindLabel(work.kind)}</Tag>
                <Tag variant="filled">{platformLabel(work.platform)}</Tag>
              </div>
              <h2 title={title}>{title}</h2>
            </div>
            {work.author_id && (
              <button
                type="button"
                className="library-viewer-author"
                aria-label={'查看本地作者：' + (work.author_name || '未知作者')}
                onClick={onOpenAuthor}
              >
                <UserAvatar url={work.author_avatar} name={work.author_name || '作者'} size={30} />
                <span>
                  <strong>{work.author_name || '未知作者'}</strong>
                  <small>进入本地作者空间</small>
                </span>
              </button>
            )}
            <div className="library-viewer-work-summary">
              <strong>{media.length} 组内容</strong>
              <span>{formatBytesValue(work.bytes)}</span>
              <small>{workMediaLabel(work)}</small>
            </div>
            <dl className="library-viewer-meta">
              <div>
                <dt>当前媒体</dt>
                <dd>{mediaKindLabel(current.kind)}</dd>
              </div>
              <div>
                <dt>大小</dt>
                <dd>{formatBytesValue(current.bytes)}</dd>
              </div>
              {!!mediaDimensions(current) && (
                <div>
                  <dt>尺寸</dt>
                  <dd>{mediaDimensions(current)}</dd>
                </div>
              )}
              {!!current.format && (
                <div>
                  <dt>格式</dt>
                  <dd>{current.format.toUpperCase()}</dd>
                </div>
              )}
              <div>
                <dt>下载于</dt>
                <dd>{formatDateTime(current.downloaded_at_ms)}</dd>
              </div>
            </dl>
            <div className="library-viewer-path" title={current.absolute_path}>
              {current.absolute_path}
            </div>
            <div className="library-viewer-actions">
              <Button
                type="primary"
                icon={<ExportOutlined />}
                onClick={() =>
                  void open(() => openDownloadFile(current.task_id, current.id), '无法打开文件')
                }
              >
                系统打开
              </Button>
              <Button
                icon={<FolderOpenOutlined />}
                onClick={() =>
                  void open(() => openDownloadDirectory(current.task_id), '无法打开所在文件夹')
                }
              >
                文件夹
              </Button>
              <Tooltip title="复制文件路径">
                <Button
                  type="text"
                  icon={<CopyOutlined />}
                  aria-label="复制文件路径"
                  onClick={() => void copy()}
                />
              </Tooltip>
            </div>
            <div className="library-viewer-links">
              <Button
                type="link"
                size="small"
                icon={<FileTextOutlined />}
                onClick={() => void navigate('/notes/' + work.note_id)}
              >
                查看笔记内容
              </Button>
              <Button
                type="link"
                size="small"
                onClick={() =>
                  void navigate(
                    '/downloads?task=' +
                      encodeURIComponent(current.task_id) +
                      '&file=' +
                      encodeURIComponent(current.id),
                  )
                }
              >
                查看下载任务
              </Button>
            </div>
          </div>
          <div className="library-viewer-work-nav">
            <Button icon={<LeftOutlined />} disabled={workIndex <= 0} onClick={onPreviousWork}>
              上一个作品
            </Button>
            <span>
              {workIndex + 1} / {workTotal}
            </span>
            <Button
              icon={<RightOutlined />}
              iconPlacement="end"
              disabled={workIndex >= workTotal - 1}
              onClick={onNextWork}
            >
              下一个作品
            </Button>
          </div>
        </aside>
      </div>
    </AppModal>
  );
}

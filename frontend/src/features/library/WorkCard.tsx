import { useState } from 'react';
import { Button, Dropdown } from 'antd';
import {
  FileImageOutlined,
  MoreOutlined,
  PlayCircleFilled,
  UserOutlined,
  VideoCameraOutlined,
  FileTextOutlined,
} from '@ant-design/icons';
import { LibraryWorkKind, type LibraryMedia, type LibraryWork } from '@/shared/contracts';
import { NoteCover } from '@/shared/components/NoteCover';
import { UserAvatar } from '@/shared/components/UserAvatar';
import { useCoverRevision } from '@/shared/cover-store';
import { downloadMediaURL } from './api';
import { VideoPlayer } from '@/shared/components/media/VideoPlayer';
import { useCardPreview } from '@/shared/components/media/useCardPreview';
import {
  formatBytesValue,
  isMotionMedia,
  isVideoMedia,
  mediaDimensions,
  platformLabel,
  workBadge,
  workCardRatio,
  workCover,
  workDisplayMedia,
} from './labels';

export type WorkCardActions = {
  openAuthor: () => void;
  openNote: () => void;
  openTask: () => void;
};

export function WorkCard({
  work,
  onOpen,
  actions,
}: {
  work: LibraryWork;
  onOpen: () => void;
  actions: WorkCardActions;
}) {
  const { ref: previewRef, previewing, start: startPreview, stop: stopPreview } = useCardPreview();
  const title = work.title || '未命名作品';
  const display = workDisplayMedia(work);
  const cover = workCover(work);
  const revision = useCoverRevision(work.note_id);
  const mediaKey = [work.note_id, display?.task_id, display?.id, cover?.id, work.cover_url].join(
    ':',
  );
  const [measured, setMeasured] = useState<{ key: string; ratio: number } | null>(null);
  const [failedVideo, setFailedVideo] = useState('');
  const ratio = measured?.key === mediaKey ? measured.ratio : workCardRatio(work);
  const measure = (next: number) => {
    if (!Number.isFinite(next) || next <= 0) return;
    setMeasured((previous) =>
      previous?.key === mediaKey && previous.ratio === next
        ? previous
        : { key: mediaKey, ratio: next },
    );
  };
  const dimensions = display ? mediaDimensions(display) : '';
  const size = formatBytesValue(work.bytes);
  const video = display && (isVideoMedia(display) || isMotionMedia(display)) ? display : undefined;
  const thumbnail = video
    ? `${downloadMediaURL(video.task_id, video.id, true)}&v=${encodeURIComponent(revision)}`
    : '';
  return (
    <article ref={previewRef} className="library-card">
      <div className="library-card-frame">
        <button
          type="button"
          className="library-card-preview"
          aria-label={'预览作品：' + title}
          title={[title, dimensions, size].filter(Boolean).join(' · ')}
          onClick={onOpen}
          onPointerEnter={(event) => {
            if (event.pointerType !== 'touch') startPreview();
          }}
          onPointerLeave={stopPreview}
          onFocus={startPreview}
          onBlur={stopPreview}
        >
          <span
            className="library-card-media"
            style={{ aspectRatio: String(ratio) }}
            onLoadCapture={(event) => {
              if (!video && event.target instanceof HTMLImageElement) {
                const image = event.target;
                if (image.naturalWidth > 0 && image.naturalHeight > 0) {
                  measure(image.naturalWidth / image.naturalHeight);
                }
              }
            }}
          >
            {video && previewing && failedVideo !== mediaKey ? (
              <VideoPlayer
                variant="card"
                src={downloadMediaURL(video.task_id, video.id)}
                poster={thumbnail}
                title={title}
                className="library-card-video is-ready"
                onLoadedMetadata={(event) => {
                  const element = event.currentTarget;
                  if (element.videoWidth && element.videoHeight)
                    measure(element.videoWidth / element.videoHeight);
                }}
                onError={() => setFailedVideo(mediaKey)}
              />
            ) : video && failedVideo !== mediaKey ? (
              <VideoCover
                key={thumbnail}
                media={video}
                thumbnail={thumbnail}
                poster={cover ? downloadMediaURL(cover.task_id, cover.id) : undefined}
                title={title}
                onRatio={measure}
                onError={() => setFailedVideo(mediaKey)}
              />
            ) : (
              <WorkCover key={mediaKey} work={work} cover={cover} title={title} />
            )}
          </span>
        </button>
        <div className="library-card-actions">
          <Dropdown
            trigger={['click']}
            placement="bottomRight"
            menu={{
              items: [
                { key: 'note', label: '查看笔记内容' },
                { key: 'task', label: '查看下载任务' },
              ],
              onClick: ({ key }) => (key === 'note' ? actions.openNote() : actions.openTask()),
            }}
          >
            <Button
              type="text"
              size="small"
              className="library-card-action"
              icon={<MoreOutlined />}
              aria-label={'更多作品操作：' + title}
            />
          </Dropdown>
        </div>
        <span className="library-card-badge">{workBadge(work)}</span>
        {!previewing &&
          (work.kind === LibraryWorkKind.WorkVideo || work.kind === LibraryWorkKind.WorkMotion) && (
            <span className="library-card-play" aria-hidden="true">
              <PlayCircleFilled />
            </span>
          )}
      </div>
      <div className="library-card-text">
        <button
          type="button"
          className="library-card-title"
          aria-label={'阅读笔记：' + title}
          title={title}
          onClick={actions.openNote}
        >
          {title}
        </button>
        <div className="library-card-byline">
          {work.author_id ? (
            <button
              type="button"
              className="library-card-author"
              aria-label={'查看本地作者：' + (work.author_name || '未知作者')}
              title={[work.author_name || '未知作者', platformLabel(work.platform)].join(' · ')}
              onClick={actions.openAuthor}
            >
              <UserAvatar url={work.author_avatar} name={work.author_name || '作者'} size={16} />
              <span>{work.author_name || '未知作者'}</span>
            </button>
          ) : (
            <span className="library-card-author is-static">
              <UserOutlined aria-hidden="true" />
              <span>未知作者</span>
            </span>
          )}
          <Button
            type="text"
            size="small"
            className="library-card-note"
            icon={<FileTextOutlined />}
            aria-label={'笔记内容：' + title}
            onClick={actions.openNote}
          >
            笔记内容
          </Button>
        </div>
      </div>
    </article>
  );
}

function VideoCover({
  thumbnail,
  ...props
}: Parameters<typeof CardVideo>[0] & { thumbnail: string }) {
  const [failed, setFailed] = useState(false);
  const [loaded, setLoaded] = useState(false);
  if (failed) return <CardVideo {...props} />;
  return (
    <img
      className={'library-card-image' + (loaded ? ' is-loaded' : '')}
      src={thumbnail}
      alt={props.title + ' 视频封面'}
      loading="lazy"
      decoding="async"
      draggable={false}
      onLoad={(event) => {
        const image = event.currentTarget;
        props.onRatio(image.naturalWidth / image.naturalHeight);
        setLoaded(true);
      }}
      onError={() => setFailed(true)}
    />
  );
}

function CardVideo({
  media,
  poster,
  title,
  onRatio,
  onError,
}: {
  media: LibraryMedia;
  poster?: string;
  title: string;
  onRatio: (ratio: number) => void;
  onError: () => void;
}) {
  const [ready, setReady] = useState(false);
  return (
    <video
      className={'library-card-video' + (ready ? ' is-ready' : '')}
      src={downloadMediaURL(media.task_id, media.id)}
      poster={poster}
      muted
      playsInline
      preload="metadata"
      aria-label={title + ' 视频预览'}
      onLoadedMetadata={(event) => {
        const video = event.currentTarget;
        if (video.videoWidth > 0 && video.videoHeight > 0) {
          onRatio(video.videoWidth / video.videoHeight);
        }
        if (Number.isFinite(video.duration) && video.duration > 0.1) {
          try {
            video.currentTime = Math.min(0.1, video.duration / 2);
          } catch {
            /* Seeking before the first frame is available is non-fatal. */
          }
        }
      }}
      onLoadedData={() => setReady(true)}
      onError={onError}
    />
  );
}

function WorkCover({
  work,
  cover,
  title,
}: {
  work: LibraryWork;
  cover: ReturnType<typeof workCover>;
  title: string;
}) {
  const [loaded, setLoaded] = useState(false);
  const [failed, setFailed] = useState(false);
  if (cover && !failed) {
    return (
      <img
        className={'library-card-image' + (loaded ? ' is-loaded' : '')}
        src={downloadMediaURL(cover.task_id, cover.id)}
        alt={title}
        loading="lazy"
        decoding="async"
        draggable={false}
        onLoad={() => setLoaded(true)}
        onError={() => setFailed(true)}
      />
    );
  }
  if (work.cover_url) {
    return (
      <NoteCover src={work.cover_url} title={title} noteID={work.note_id} version={work.note_id} />
    );
  }
  if (work.kind === LibraryWorkKind.WorkVideo || work.kind === LibraryWorkKind.WorkMotion) {
    return (
      <span className="library-card-fallback">
        {work.kind === LibraryWorkKind.WorkVideo ? <VideoCameraOutlined /> : <PlayCircleFilled />}
        <span>{work.kind === LibraryWorkKind.WorkVideo ? '视频文件' : '实况文件'}</span>
      </span>
    );
  }
  return (
    <span className="library-card-fallback">
      <FileImageOutlined />
      <span>封面不可用</span>
    </span>
  );
}

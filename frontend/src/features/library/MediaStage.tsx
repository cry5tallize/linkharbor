import { useEffect, useRef, useState } from 'react';
import { Alert, Button } from 'antd';
import { LoadingOutlined } from '@ant-design/icons';
import type { LibraryMedia } from '@/shared/contracts';
import { downloadMediaURL } from './api';
import { fileName, isImageMedia } from './labels';

export function MediaStage({
  media,
  onOpenFallback,
  active = true,
  muted = false,
  loop = false,
  onMutedChange,
}: {
  media: LibraryMedia;
  onOpenFallback: () => void;
  active?: boolean;
  muted?: boolean;
  loop?: boolean;
  onMutedChange?: (muted: boolean) => void;
}) {
  const [state, setState] = useState<'loading' | 'ready' | 'error'>('loading');
  const video = useRef<HTMLVideoElement>(null);
  useEffect(() => {
    const element = video.current;
    if (!element) return;
    if (active) void element.play().catch(() => undefined);
    else element.pause();
    let resume = false;
    const onVisibility = () => {
      if (document.hidden) {
        resume = !element.paused;
        element.pause();
      } else if (active && resume) void element.play().catch(() => undefined);
    };
    document.addEventListener('visibilitychange', onVisibility);
    return () => {
      element.pause();
      document.removeEventListener('visibilitychange', onVisibility);
    };
  }, [active]);
  const source = downloadMediaURL(media.task_id, media.id);
  if (isImageMedia(media)) {
    return (
      <div className="library-viewer-canvas">
        {state === 'loading' && (
          <span className="library-viewer-loading" role="status" aria-label="正在加载图片">
            <LoadingOutlined />
          </span>
        )}
        {state === 'error' ? (
          <Alert
            type="warning"
            showIcon
            title="文件不可用或图片格式不支持内置预览"
            action={<Button onClick={onOpenFallback}>系统打开</Button>}
          />
        ) : (
          <img
            className={'library-viewer-image' + (state === 'ready' ? ' is-ready' : '')}
            src={source}
            alt={fileName(media.relative_path)}
            draggable={false}
            onLoad={() => setState('ready')}
            onError={() => setState('error')}
          />
        )}
      </div>
    );
  }
  return (
    <div className="library-viewer-canvas is-dark">
      {state === 'error' ? (
        <Alert
          type="warning"
          showIcon
          title="视频文件不可用或格式不支持内置播放"
          action={<Button onClick={onOpenFallback}>系统打开</Button>}
        />
      ) : (
        <video
          ref={video}
          className="library-viewer-video"
          src={source}
          controls
          autoPlay={active}
          muted={muted}
          loop={loop}
          onVolumeChange={(event) => onMutedChange?.(event.currentTarget.muted)}
          playsInline
          preload="metadata"
          onLoadedMetadata={() => setState('ready')}
          onError={() => setState('error')}
        />
      )}
    </div>
  );
}

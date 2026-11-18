import { useState } from 'react';
import { Alert, Button } from 'antd';
import { LoadingOutlined } from '@ant-design/icons';
import type { LibraryMedia } from '@/shared/contracts';
import { downloadMediaURL } from './api';
import { fileName, isImageMedia } from './labels';
import { VideoPlayer } from '@/shared/components/media/VideoPlayer';

export function MediaStage({
  media,
  onOpenFallback,
  active = true,
  muted,
  loop = false,
  onMutedChange,
  variant = 'preview',
  initialTime,
  onProgress,
  onNext,
  nextLabel,
}: {
  media: LibraryMedia;
  variant?: 'preview' | 'feed';
  initialTime?: number;
  onProgress?: (time: number) => void;
  onNext?: () => void;
  nextLabel?: string;
  onOpenFallback: () => void;
  active?: boolean;
  muted?: boolean;
  loop?: boolean;
  onMutedChange?: (muted: boolean) => void;
}) {
  const [state, setState] = useState<'loading' | 'ready' | 'error'>('loading');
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
      <VideoPlayer
        src={source}
        poster={downloadMediaURL(media.task_id, media.id, true)}
        title={fileName(media.relative_path)}
        variant={variant}
        initialTime={initialTime}
        onProgress={onProgress}
        onNext={onNext}
        nextLabel={nextLabel}
        active={active}
        autoPlay={active}
        muted={muted}
        loop={loop}
        onMutedChange={onMutedChange}
        onOpenFallback={onOpenFallback}
      />
    </div>
  );
}

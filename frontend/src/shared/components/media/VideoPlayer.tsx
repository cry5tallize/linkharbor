import { useCallback, useRef, useState, type ReactEventHandler } from 'react';
import { I18nProvider } from '@videojs/react';
import { Video, VideoPlayer as VideoProvider } from '@videojs/react/video';
import { ReloadOutlined, ExportOutlined } from '@ant-design/icons';
import { PlayerFrame } from './PlayerFrame';
import { PlayerControls } from './PlayerControls';
import { playbackPreferences, rememberPlayback } from './playback-session';
import { usePlaybackCoordinator } from './usePlaybackCoordinator';
import './video-player.css';

export type VideoPlayerProps = {
  src: string;
  title?: string;
  poster?: string;
  variant?: 'preview' | 'feed' | 'card';
  layout?: 'fill' | 'inline';
  active?: boolean;
  autoPlay?: boolean;
  muted?: boolean;
  loop?: boolean;
  className?: string;
  errorHint?: string;
  onMutedChange?: (muted: boolean) => void;
  onOpenFallback?: () => void;
  onError?: ReactEventHandler<HTMLVideoElement>;
  onLoadedMetadata?: ReactEventHandler<HTMLVideoElement>;
  initialTime?: number;
  onProgress?: (time: number) => void;
  onNext?: () => void;
  nextLabel?: string;
};

export function VideoPlayer(props: VideoPlayerProps) {
  const [attempt, setAttempt] = useState(0);
  if (props.variant === 'card') return <CardVideo key={props.src} {...props} />;
  return (
    <I18nProvider locale="zh-CN">
      <VideoProvider key={`${props.src}:${attempt}`} title={props.title} poster={props.poster}>
        <PlayerContent {...props} onRetry={() => setAttempt((value) => value + 1)} />
      </VideoProvider>
    </I18nProvider>
  );
}

function PlayerContent({
  src,
  title,
  poster,
  variant = 'preview',
  layout = 'fill',
  active = true,
  autoPlay = false,
  muted,
  loop,
  className = '',
  errorHint,
  onMutedChange,
  onOpenFallback,
  onError,
  onLoadedMetadata,
  initialTime = 0,
  onProgress,
  onNext,
  nextLabel = '下一个',
  onRetry,
}: VideoPlayerProps & { onRetry: () => void }) {
  const video = useRef<HTMLVideoElement>(null);
  const [failed, setFailed] = useState(false);
  const [blocked, setBlocked] = useState(false);
  const [ended, setEnded] = useState(false);
  const [initial] = useState(playbackPreferences);
  const onBlocked = useCallback(() => setBlocked(true), []);
  usePlaybackCoordinator(
    video,
    variant === 'feed' ? 'feed' : 'preview',
    active,
    autoPlay,
    onBlocked,
  );
  return (
    <PlayerFrame
      layout={layout}
      className={`lh-player--${variant} ${className}`}
      aria-label={title ? `视频播放器：${title}` : '视频播放器'}
      tabIndex={0}
    >
      <Video
        ref={video}
        src={src}
        poster={poster}
        className="lh-player-video"
        fallback="当前环境无法播放视频。"
        playsInline
        preload="metadata"
        autoPlay={active && autoPlay}
        muted={muted ?? initial.muted}
        loop={loop ?? variant === 'feed'}
        onPlaying={() => {
          setBlocked(false);
          setEnded(false);
        }}
        onEnded={() => setEnded(true)}
        onSeeked={(event) => {
          if (event.currentTarget.currentTime < event.currentTarget.duration) setEnded(false);
        }}
        onTimeUpdate={(event) => onProgress?.(event.currentTarget.currentTime)}
        onPause={(event) => onProgress?.(event.currentTarget.currentTime)}
        onVolumeChange={(event) => {
          rememberPlayback(event.currentTarget);
          onMutedChange?.(event.currentTarget.muted);
        }}
        onRateChange={(event) => rememberPlayback(event.currentTarget)}
        onLoadedMetadata={(event) => {
          const element = event.currentTarget;
          if (
            initialTime > 0 &&
            Number.isFinite(element.duration) &&
            initialTime < element.duration
          )
            element.currentTime = initialTime;
          onLoadedMetadata?.(event);
        }}
        onError={(event) => {
          setFailed(true);
          onError?.(event);
        }}
      />
      {failed ? (
        <div className="lh-player-error" role="alert">
          <strong>文件不可用或格式不支持内置预览</strong>
          <span>{errorHint || '可以重试，或使用系统播放器打开。'}</span>
          <div>
            <button type="button" aria-label="重试播放" onClick={onRetry}>
              <ReloadOutlined aria-hidden="true" />
              重试播放
            </button>
            {onOpenFallback && (
              <button type="button" aria-label="系统打开" onClick={onOpenFallback}>
                <ExportOutlined aria-hidden="true" />
                系统打开
              </button>
            )}
          </div>
        </div>
      ) : (
        <>
          <PlayerControls variant={variant === 'feed' ? 'feed' : 'preview'} hideStart={ended} />
          {ended && variant !== 'feed' && (
            <div className="lh-player-ended" role="group" aria-label="播放结束操作">
              <span>播放结束</span>
              <div>
                <button
                  type="button"
                  onClick={() => {
                    const element = video.current;
                    if (element) {
                      setEnded(false);
                      element.currentTime = 0;
                      void element.play().catch(onBlocked);
                    }
                  }}
                >
                  重新播放
                </button>
                {onNext && (
                  <button type="button" onClick={onNext}>
                    {nextLabel}
                  </button>
                )}
              </div>
            </div>
          )}
          {blocked && (
            <span className="lh-player-autoplay-hint" role="status">
              点击播放视频
            </span>
          )}
        </>
      )}
    </PlayerFrame>
  );
}

/** Cards share lifecycle policy without mounting a full control/store tree. */
function CardVideo({
  src,
  poster,
  title,
  active = true,
  onError,
  onLoadedMetadata,
  className = '',
}: VideoPlayerProps) {
  const video = useRef<HTMLVideoElement>(null);
  usePlaybackCoordinator(video, 'card', active, true);
  return (
    <Video
      ref={video}
      src={src}
      poster={poster}
      className={`lh-player-card ${className}`}
      fallback={null}
      muted
      playsInline
      loop
      preload="metadata"
      autoPlay={active}
      aria-label={title ? `${title} 视频预览` : '视频预览'}
      onError={onError}
      onLoadedMetadata={onLoadedMetadata}
    />
  );
}

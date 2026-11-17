import { useEffect, type RefObject } from 'react';
import { claimPlayback, playbackPreferences, registerPlayback } from './playback-session';

export function usePlaybackCoordinator(
  ref: RefObject<HTMLVideoElement | null>,
  kind: 'preview' | 'feed' | 'card',
  active: boolean,
  autoPlay: boolean,
  onAutoplayBlocked?: () => void,
) {
  useEffect(() => {
    const video = ref.current;
    if (!video) return;
    const preferences = playbackPreferences();
    video.volume = kind === 'card' ? 0 : preferences.volume;
    video.playbackRate = kind === 'card' ? 1 : preferences.playbackRate;
    const unregister = registerPlayback(video, kind);
    const onPlay = () => claimPlayback(video);
    let resume = false;
    const onVisibility = () => {
      if (document.hidden) {
        resume = !video.paused && !video.ended;
        video.pause();
      } else if (resume && active) {
        resume = false;
        void video.play().catch(() => undefined);
      }
    };
    video.addEventListener('play', onPlay);
    document.addEventListener('visibilitychange', onVisibility);
    return () => {
      video.removeEventListener('play', onPlay);
      document.removeEventListener('visibilitychange', onVisibility);
      unregister();
    };
  }, [ref, kind, active]);

  useEffect(() => {
    const video = ref.current;
    if (!video) return;
    if (!active) video.pause();
    else if (autoPlay && !document.hidden)
      void video.play().catch((error: DOMException) => {
        if (error.name === 'NotAllowedError') onAutoplayBlocked?.();
      });
  }, [ref, active, autoPlay, onAutoplayBlocked]);
}

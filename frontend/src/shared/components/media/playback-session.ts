type PlaybackKind = 'preview' | 'feed' | 'card';
const players = new Map<HTMLVideoElement, PlaybackKind>();
const preferences = { muted: false, volume: 1, playbackRate: 1 };

export const playbackPreferences = () => ({ ...preferences });

export function rememberPlayback(video: HTMLVideoElement) {
  preferences.muted = video.muted;
  preferences.volume = video.volume;
  preferences.playbackRate = video.playbackRate;
}

export function registerPlayback(video: HTMLVideoElement, kind: PlaybackKind) {
  players.set(video, kind);
  return () => {
    players.delete(video);
    video.pause();
  };
}

/** Hover previews never interrupt a viewer's explicitly started playback. */
export function claimPlayback(video: HTMLVideoElement) {
  const kind = players.get(video);
  if (
    kind === 'card' &&
    [...players].some(
      ([other, otherKind]) =>
        other !== video && otherKind !== 'card' && !other.paused && !other.ended,
    )
  ) {
    video.pause();
    return;
  }
  for (const other of players.keys()) if (other !== video && !other.paused) other.pause();
}

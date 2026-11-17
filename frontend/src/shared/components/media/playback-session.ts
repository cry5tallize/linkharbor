type PlaybackKind = 'preview' | 'feed' | 'card';
const players = new Map<HTMLVideoElement, PlaybackKind>();
const storageKey = 'linkharbor.playback-preferences.v1';
const preferences = { muted: false, volume: 1, playbackRate: 1 };
let stored = false;
try {
  const value = JSON.parse(localStorage.getItem(storageKey) || 'null');
  if (
    value &&
    typeof value.muted === 'boolean' &&
    Number.isFinite(value.volume) &&
    value.volume >= 0 &&
    value.volume <= 1 &&
    Number.isFinite(value.playbackRate) &&
    value.playbackRate >= 0.25 &&
    value.playbackRate <= 4
  ) {
    Object.assign(preferences, {
      muted: value.muted,
      volume: value.volume,
      playbackRate: value.playbackRate,
    });
    stored = true;
  }
} catch {
  /* Unavailable or invalid preference storage does not prevent playback. */
}

export const hasStoredPlaybackPreferences = () => stored;

export const playbackPreferences = () => ({ ...preferences });

export function rememberPlayback(video: HTMLVideoElement) {
  preferences.muted = video.muted;
  preferences.volume = video.volume;
  preferences.playbackRate = video.playbackRate;
  try {
    localStorage.setItem(storageKey, JSON.stringify(preferences));
    stored = true;
  } catch {
    /* Keep this session's chosen values if storage is unavailable. */
  }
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

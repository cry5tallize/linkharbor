import { beforeEach, describe, expect, it, vi } from 'vitest';
import {
  claimPlayback,
  playbackPreferences,
  registerPlayback,
  rememberPlayback,
} from './playback-session';

beforeEach(() => {
  vi.spyOn(HTMLMediaElement.prototype, 'pause').mockImplementation(function (
    this: HTMLVideoElement,
  ) {
    Object.defineProperty(this, 'paused', { configurable: true, value: true });
  });
});

function playingVideo() {
  const video = document.createElement('video');
  Object.defineProperty(video, 'paused', { configurable: true, value: false });
  return video;
}

describe('shared playback coordination', () => {
  it('pauses other players when a foreground preview starts', () => {
    const old = playingVideo(),
      next = playingVideo();
    const stopOld = registerPlayback(old, 'feed'),
      stopNext = registerPlayback(next, 'preview');
    try {
      claimPlayback(next);
      expect(old.paused).toBe(true);
      expect(next.paused).toBe(false);
    } finally {
      stopOld();
      stopNext();
    }
  });
  it('does not let a hover preview interrupt foreground playback', () => {
    const main = playingVideo(),
      hover = playingVideo();
    const stopMain = registerPlayback(main, 'preview'),
      stopHover = registerPlayback(hover, 'card');
    try {
      claimPlayback(hover);
      expect(main.paused).toBe(false);
      expect(hover.paused).toBe(true);
    } finally {
      stopMain();
      stopHover();
    }
  });
  it('remembers volume, mute and speed for the next foreground player', () => {
    const video = document.createElement('video');
    video.volume = 0.4;
    video.muted = true;
    video.playbackRate = 1.5;
    rememberPlayback(video);
    expect(playbackPreferences()).toEqual({ volume: 0.4, muted: true, playbackRate: 1.5 });
    video.volume = 1;
    video.muted = false;
    video.playbackRate = 1;
    rememberPlayback(video);
  });
});

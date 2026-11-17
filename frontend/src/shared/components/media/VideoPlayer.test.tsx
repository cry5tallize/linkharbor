import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { VideoPlayer } from './VideoPlayer';

beforeEach(() => {
  vi.spyOn(HTMLMediaElement.prototype, 'play').mockImplementation(function (
    this: HTMLVideoElement,
  ) {
    Object.defineProperty(this, 'paused', { configurable: true, value: false });
    this.dispatchEvent(new Event('play'));
    this.dispatchEvent(new Event('playing'));
    return Promise.resolve();
  });
  vi.spyOn(HTMLMediaElement.prototype, 'pause').mockImplementation(function (
    this: HTMLVideoElement,
  ) {
    Object.defineProperty(this, 'paused', { configurable: true, value: true });
    this.dispatchEvent(new Event('pause'));
  });
});

describe('shared video player', () => {
  it('starts a preview only after an explicit play and releases it on close', async () => {
    const view = render(<VideoPlayer src="/local/video.mp4" />);
    expect(HTMLMediaElement.prototype.play).not.toHaveBeenCalled();
    fireEvent.click(screen.getByRole('button', { name: '播放视频' }));
    await waitFor(() => expect(view.container.querySelector('video')?.paused).toBe(false));
    view.unmount();
    expect(HTMLMediaElement.prototype.pause).toHaveBeenCalled();
  });
  it('retries with a fresh player and keeps system-open recovery', () => {
    const open = vi.fn();
    const view = render(<VideoPlayer src="/local/video.mp4" onOpenFallback={open} />);
    const previous = view.container.querySelector('video')!;
    fireEvent.error(previous);
    expect(screen.getByRole('alert')).toHaveTextContent('文件不可用或格式不支持内置预览');
    fireEvent.click(screen.getByRole('button', { name: '系统打开' }));
    expect(open).toHaveBeenCalledOnce();
    fireEvent.click(screen.getByRole('button', { name: '重试播放' }));
    expect(screen.queryByRole('alert')).not.toBeInTheDocument();
    expect(view.container.querySelector('video')).not.toBe(previous);
  });
  it('forces silent looping card previews without mounting full controls', () => {
    const { container } = render(<VideoPlayer variant="card" src="/local/video.mp4" />);
    expect(container.querySelector('video')?.muted).toBe(true);
    expect(container.querySelector('video')?.loop).toBe(true);
    expect(container.querySelector('.lh-player-controls')).toBeNull();
  });
});

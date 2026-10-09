import { act, fireEvent, render, screen, within } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import { DownloadState, type DownloadTask } from '@/shared/contracts';
import { registerWindowBlocker } from '@/shared/overlay-state';
import { DownloadMetrics } from './DownloadMetrics';
import { progressStore } from './progress-store';
import { resetTaskViews } from './task-view-state';

beforeEach(() => {
  progressStore.reset();
  resetTaskViews();
});
afterEach(() => progressStore.release());
const task = {
  id: 'live',
  state: DownloadState.Running,
  revision: 1,
  updated_at_ms: 1,
  transferred_bytes: 0,
  current_bytes: 0,
  current_total: 4096,
} as DownloadTask;
function sample() {
  act(() => {
    progressStore.merge([task], true, false, 0);
    const now = Date.now();
    progressStore.setMetrics({
      revision: 1,
      sampled_at_ms: now,
      expires_at_ms: now + 3000,
      window_ms: 60000,
      speed: 2048,
      transferred: 2048,
      running: 1,
      queued: 0,
      paused: 0,
      limited: false,
      rates: [{ id: 'live', speed: 2048 }],
      history: [
        { at_ms: now - 1000, speed: 0 },
        { at_ms: now, speed: 2048 },
      ],
    });
  });
}
describe('floating download metrics', () => {
  it('shows live rate, queue and transfer with real chart samples and preserves unknown connection state', () => {
    render(<DownloadMetrics />);
    expect(screen.getByText('连接恢复中')).toBeInTheDocument();
    expect(screen.getByText('等待速度采样')).toBeInTheDocument();
    sample();
    expect(screen.getByText('2.0 KiB/s', { selector: 'strong' })).toBeInTheDocument();
    expect(screen.getByText('2.0 KiB')).toBeInTheDocument();
    expect(screen.getByRole('img', { name: /最近60秒下载速度，已采样2秒/ })).toBeInTheDocument();
    const readings = screen.getByLabelText('下载实时指标').querySelector('dl')!;
    expect(within(readings).getByText('1')).toBeInTheDocument();
    expect(within(readings).getByText('0')).toBeInTheDocument();
    fireEvent.keyDown(screen.getByRole('group', { name: '速度采样' }), { key: 'Home' });
    expect(screen.getByText('1 秒前 · 0 B/s')).toBeInTheDocument();
    act(() => progressStore.merge([], false));
    expect(progressStore.metrics().history).toEqual([0, 2048]);
    expect(screen.getByText('连接恢复中')).toBeInTheDocument();
    expect(within(readings).getAllByText('—')).toHaveLength(2);
  });
  it('collapses to live speed and remembers the preference when returning', () => {
    sample();
    const view = render(<DownloadMetrics />);
    fireEvent.click(screen.getByRole('button', { name: '收起下载指标' }));
    expect(screen.getByRole('button', { name: '展开下载指标' })).toHaveAttribute(
      'aria-expanded',
      'false',
    );
    expect(screen.getByText('2.0 KiB/s')).toBeInTheDocument();
    expect(screen.queryByRole('img', { name: /最近60秒下载速度/ })).not.toBeInTheDocument();
    view.unmount();
    render(<DownloadMetrics />);
    expect(screen.getByRole('button', { name: '展开下载指标' })).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: '展开下载指标' }));
    expect(screen.getByRole('button', { name: '收起下载指标' })).toHaveAttribute(
      'aria-expanded',
      'true',
    );
    expect(screen.getByRole('img', { name: /最近60秒下载速度/ })).toBeInTheDocument();
  });
  it('stays out of previews and blocking dialogs', () => {
    const view = render(<DownloadMetrics hidden />);
    expect(screen.queryByLabelText('下载实时指标')).not.toBeInTheDocument();
    view.rerender(<DownloadMetrics />);
    let release!: () => void;
    act(() => {
      release = registerWindowBlocker();
    });
    expect(screen.queryByLabelText('下载实时指标')).not.toBeInTheDocument();
    act(() => release());
    expect(screen.getByLabelText('下载实时指标')).toBeInTheDocument();
  });
});

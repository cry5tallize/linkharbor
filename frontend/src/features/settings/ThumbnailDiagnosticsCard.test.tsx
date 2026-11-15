import { act, fireEvent, render, screen, within } from '@testing-library/react';
import type { ReactNode } from 'react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { afterEach, describe, expect, it, vi } from 'vitest';
import type { VideoThumbnailDiagnostics } from '@/shared/contracts';
import { ThumbnailDiagnosticsCard } from './ThumbnailDiagnosticsCard';
import { getThumbnailDiagnostics } from './api';

vi.mock('./api', () => ({ getThumbnailDiagnostics: vi.fn() }));

const summary: VideoThumbnailDiagnostics['session'] = {
  attempts: 2,
  h264_attempts: 1,
  h265_attempts: 1,
  codec_stats_since_ms: 1791024000000,
  native_attempts: 2,
  native_successes: 1,
  native_average_duration_ms: 0.5,
  fallbacks: 1,
  ffmpeg_attempts: 1,
  ffmpeg_successes: 1,
  ffmpeg_average_duration_ms: 12,
  last_total_duration_ms: 12.5,
  failures: 0,
  cancellations: 0,
  recent: [
    {
      id: 'attempt',
      at_ms: 1791024000000,
      container: 'mp4',
      codec: 'hevc',
      preferred_provider: 'pure_go',
      final_provider: 'ffmpeg',
      status: 'ffmpeg_fallback_success',
      fallback_reason: 'format_unsupported',
      native_duration_ms: 0.5,
      ffmpeg_duration_ms: 12,
      total_duration_ms: 12.5,
      output_bytes: 1024,
      native_attempted: true,
      native_succeeded: false,
      ffmpeg_attempted: true,
      ffmpeg_succeeded: true,
    },
  ],
};
const diagnostics: VideoThumbnailDiagnostics = {
  ffmpeg_available: true,
  persistent: true,
  pending: 0,
  dropped: 0,
  session: summary,
  lifetime: {
    ...summary,
    attempts: 10,
    native_attempts: 10,
    native_successes: 9,
    h264_attempts: 7,
    h265_attempts: 3,
  },
};

function setup(props: { automatic?: boolean; visible?: boolean } = {}, data = diagnostics) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  vi.mocked(getThumbnailDiagnostics).mockResolvedValue(data);
  const wrapper = ({ children }: { children: ReactNode }) => (
    <QueryClientProvider client={client}>{children}</QueryClientProvider>
  );
  return { client, ...render(<ThumbnailDiagnosticsCard {...props} />, { wrapper }) };
}

afterEach(() => vi.useRealTimers());

describe('thumbnail diagnostics', () => {
  it('switches scopes locally and expands redacted details', async () => {
    setup();
    await screen.findByText('共 2 次');
    expect(
      within(screen.getByRole('group', { name: '编码提取次数' })).getAllByText('1'),
    ).toHaveLength(2);
    expect(screen.getByText('50.0%')).toBeInTheDocument();
    expect(screen.getByText('<1 ms')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: '展开提取详情 1' }));
    expect(screen.getByText('兜底或失败原因：位深或色度不支持')).toBeVisible();
    fireEvent.click(screen.getByText('历史累计'));
    expect(screen.getByText('共 10 次')).toBeInTheDocument();
    expect(
      within(screen.getByRole('group', { name: '编码提取次数' })).getByText('7'),
    ).toBeInTheDocument();
    expect(
      within(screen.getByRole('group', { name: '编码提取次数' })).getByText('3'),
    ).toBeInTheDocument();
    expect(screen.getByText('90.0%')).toBeInTheDocument();
    expect(getThumbnailDiagnostics).toHaveBeenCalledTimes(1);
  });

  it('preserves data when refresh fails and reports persistence gaps', async () => {
    setup(
      {},
      {
        ...diagnostics,
        pending: 2,
        dropped: 3,
        persistence_error: '指标写入失败，正在重试。',
      },
    );
    await screen.findByText('2 条记录等待保存');
    expect(screen.getByText('有 3 条记录未进入历史统计')).toBeInTheDocument();
    vi.mocked(getThumbnailDiagnostics).mockRejectedValueOnce(new Error('读取失败'));
    fireEvent.click(screen.getByRole('button', { name: '刷新视频缩略图诊断' }));
    await screen.findByText('刷新失败，保留上次诊断');
    expect(screen.getByText('共 2 次')).toBeInTheDocument();
    expect(screen.getByText('MP4')).toBeInTheDocument();
  });

  it('shows missing samples separately from actual sub-millisecond timings', async () => {
    setup(
      {},
      {
        ...diagnostics,
        persistent: false,
        session: { ...summary, attempts: 0, native_attempts: 0, ffmpeg_attempts: 0, recent: [] },
      },
    );
    await screen.findByText('尚未生成视频缩略图');
    expect(screen.getAllByText('—').length).toBeGreaterThanOrEqual(4);
    expect(screen.getByRole('radio', { name: '历史累计' })).toBeDisabled();
  });

  it('polls only while visible and automatic refresh is enabled', async () => {
    vi.useFakeTimers();
    const view = setup({ automatic: false, visible: false });
    await act(async () => {
      await vi.advanceTimersByTimeAsync(10000);
    });
    expect(getThumbnailDiagnostics).not.toHaveBeenCalled();
    view.rerender(<ThumbnailDiagnosticsCard automatic={false} visible />);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(1);
    });
    expect(getThumbnailDiagnostics).toHaveBeenCalledTimes(1);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(15000);
    });
    expect(getThumbnailDiagnostics).toHaveBeenCalledTimes(1);
    view.rerender(<ThumbnailDiagnosticsCard automatic visible />);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(5001);
    });
    expect(getThumbnailDiagnostics).toHaveBeenCalledTimes(2);
    view.rerender(<ThumbnailDiagnosticsCard automatic visible={false} />);
    await act(async () => {
      await vi.advanceTimersByTimeAsync(15000);
    });
    expect(getThumbnailDiagnostics).toHaveBeenCalledTimes(2);
    view.unmount();
    await act(async () => {
      await vi.advanceTimersByTimeAsync(15000);
    });
    expect(getThumbnailDiagnostics).toHaveBeenCalledTimes(2);
  });
});

import { render, screen, fireEvent, waitFor, within } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { describe, expect, it, vi } from 'vitest';
import {
  Profile,
  ThemeMode,
  type Bootstrap,
  type General,
  type VideoThumbnailDiagnostics,
} from '@/shared/contracts';
import { RuntimeState } from '../../../bindings/github.com/cry5tallize/linkharbor/internal/bridge/dto/models';
import { BootstrapContext, bootstrapKey } from '@/app/bootstrap-context';
import { ThemeProvider } from '@/app/theme/ThemeProvider';
import { MemoryRouter } from 'react-router';
import { monitoringFixture } from '@/test/monitoring-fixtures';
import { Component } from './route';
import {
  chooseOutputDirectory,
  updateGeneral,
  getMonitoringView,
  getThumbnailDiagnostics,
} from './api';

vi.mock('./api', () => ({
  chooseOutputDirectory: vi.fn(),
  updateGeneral: vi.fn(),
  getMonitoringView: vi.fn(),
  getThumbnailDiagnostics: vi.fn(),
}));
vi.mock('./MonitoringCharts', () => ({ default: () => <div>运行趋势</div> }));
vi.mock('./CoverCacheSettings', () => ({ CoverCacheSettings: () => <div>封面缓存</div> }));

const bootstrap: Bootstrap = {
  name: 'LinkHarbor',
  version: '0.1.0',
  profile: Profile.Development,
  state: RuntimeState.StateReady,
  data_directory: 'D:\\data',
  default_download_directory: 'D:\\data\\downloads',
  schema_version: 1,
  settings: {
    schema_version: 1,
    theme_mode: ThemeMode.ThemeSystem,
    max_concurrent_notes: 4,
    output_directory: '',
    revision: 1,
    updated_at_ms: 1_791_024_000_987,
  },
};

const thumbnailSummary: VideoThumbnailDiagnostics['session'] = {
  attempts: 0,
  h264_attempts: 0,
  h265_attempts: 0,
  codec_stats_since_ms: 0,
  native_attempts: 0,
  native_successes: 0,
  fallbacks: 0,
  ffmpeg_attempts: 0,
  ffmpeg_successes: 0,
  native_average_duration_ms: 0,
  ffmpeg_average_duration_ms: 0,
  last_total_duration_ms: 0,
  failures: 0,
  cancellations: 0,
  recent: [],
};
const thumbnailDiagnostics: VideoThumbnailDiagnostics = {
  ffmpeg_available: true,
  session: thumbnailSummary,
  lifetime: thumbnailSummary,
  persistent: true,
  pending: 0,
  dropped: 0,
};
const preferences = () => within(document.getElementById('settings-preferences')!);

function renderSettings(
  overrides: Partial<General> = {},
  initialEntry = '/settings',
  diagnostics: VideoThumbnailDiagnostics = thumbnailDiagnostics,
) {
  vi.mocked(getMonitoringView).mockResolvedValue(monitoringFixture());
  vi.mocked(getThumbnailDiagnostics).mockResolvedValue(diagnostics);
  const configured = { ...bootstrap, settings: { ...bootstrap.settings, ...overrides } };
  const client = new QueryClient({ defaultOptions: { mutations: { retry: false } } });
  client.setQueryData(bootstrapKey, configured);
  render(
    <QueryClientProvider client={client}>
      <BootstrapContext value={configured}>
        <ThemeProvider mode={configured.settings.theme_mode}>
          <MemoryRouter initialEntries={[initialEntry]}>
            <Component />
          </MemoryRouter>
        </ThemeProvider>
      </BootstrapContext>
    </QueryClientProvider>,
  );
  return client;
}

describe('settings commands', () => {
  it('keeps the last metrics sample when refresh fails', async () => {
    renderSettings({}, '/settings?tab=monitoring');
    await screen.findByText('用户列表页面');
    vi.mocked(getMonitoringView).mockRejectedValueOnce(new Error('指标暂时不可用'));
    fireEvent.click(screen.getByLabelText('刷新缓存指标'));
    await screen.findAllByText('刷新失败，保留上次采样');
    expect(screen.getByText('用户列表页面')).toBeInTheDocument();
    expect(screen.getAllByText('指标暂时不可用').length).toBeGreaterThan(0);
  });
  it('shows unified cache metrics and refreshes without saving preferences', async () => {
    renderSettings({}, '/settings?section=cache');
    await screen.findByText('用户列表页面');
    expect(screen.getByText('缓存指标')).toBeInTheDocument();
    expect(screen.getByText('收藏笔记')).toBeInTheDocument();
    expect(screen.getAllByText('50.0%')).toHaveLength(3);
    expect(getMonitoringView).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByLabelText('刷新缓存指标'));
    await waitFor(() => expect(getMonitoringView).toHaveBeenCalledTimes(2));
    expect(updateGeneral).not.toHaveBeenCalled();
    expect(screen.queryByRole('region', { name: '保存设置' })).not.toBeInTheDocument();
  });
  it('uses Statistic for runtime details and explains GC metrics via focusable icons', async () => {
    renderSettings({}, '/settings?tab=monitoring');
    await screen.findByText('区间 GC 暂停 P95');
    expect(screen.getByRole('heading', { name: '运行详情' })).toBeInTheDocument();
    expect(screen.queryByRole('region', { name: '垃圾回收' })).not.toBeInTheDocument();
    fireEvent.click(screen.getByText('垃圾回收'));
    const gc = await screen.findByRole('region', { name: '垃圾回收' });
    expect(gc.querySelectorAll('.ant-statistic').length).toBe(8);
    fireEvent.click(screen.getByText('内存与分配'));
    expect(
      screen.getByRole('region', { name: '内存与分配' }).querySelectorAll('.ant-statistic').length,
    ).toBe(8);
    const pauseHelp = within(gc).getByRole('button', { name: '说明：暂停 P50 / P95 / P99' });
    fireEvent.focus(pauseHelp);
    expect(await screen.findByText(/不是一次完整 GC 从开始到结束的耗时/)).toBeInTheDocument();
    expect(within(gc).getByText('0.032 ms / 0.064 ms / 0.064 ms')).toBeInTheDocument();
    expect(within(gc).getByRole('button', { name: '说明：累计 GC / Assist CPU' })).toBeVisible();
    expect(screen.getByRole('button', { name: '说明：区间分配速率' })).toBeVisible();
    fireEvent.click(screen.getByText('数据库连接池'));
    expect(screen.getByRole('button', { name: '说明：累计等待' })).toBeVisible();
  }, 30000);
  it('defaults to general settings without starting a monitoring query', () => {
    renderSettings();
    expect(screen.getByRole('tab', { name: '常规设置' })).toHaveAttribute('aria-selected', 'true');
    expect(screen.queryByText('应用运行监控')).not.toBeInTheDocument();
    expect(getMonitoringView).not.toHaveBeenCalled();
    expect(getThumbnailDiagnostics).not.toHaveBeenCalled();
    expect(screen.queryByText('视频缩略图诊断')).not.toBeInTheDocument();
  });
  it('preserves dirty preferences and theme preview across tabs', async () => {
    renderSettings();
    fireEvent.change(preferences().getByRole('textbox', { name: '默认下载目录' }), {
      target: { value: 'D:\\Unsaved' },
    });
    fireEvent.click(preferences().getByRole('radio', { name: /深色/ }));
    fireEvent.click(screen.getByRole('tab', { name: '指标监控' }));
    await screen.findByText('应用运行监控');
    expect(screen.queryByRole('button', { name: '保存偏好' })).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('tab', { name: '常规设置' }));
    expect(preferences().getByRole('textbox', { name: '默认下载目录' })).toHaveValue('D:\\Unsaved');
    expect(document.documentElement.dataset.theme).toBe('dark');
    expect(screen.getByRole('button', { name: '保存偏好' })).toBeVisible();
    expect(updateGeneral).not.toHaveBeenCalled();
  }, 15000);
  it('saves generated numeric modes and the expected revision', async () => {
    const saved = { ...bootstrap.settings, theme_mode: ThemeMode.ThemeDark, revision: 2 };
    vi.mocked(updateGeneral).mockResolvedValue(saved);
    const client = renderSettings();
    fireEvent.click(screen.getByText('深色'));
    expect(document.documentElement.dataset.theme).toBe('dark');
    fireEvent.click(await screen.findByLabelText('保存偏好'));
    await waitFor(() =>
      expect(updateGeneral).toHaveBeenCalledWith({
        theme_mode: ThemeMode.ThemeDark,
        max_concurrent_notes: 4,
        output_directory: '',
        expected_revision: 1,
      }),
    );
    await waitFor(() =>
      expect(client.getQueryData<Bootstrap>(bootstrapKey)?.settings.revision).toBe(2),
    );
  });
  it('keeps the output path when the native chooser is canceled', async () => {
    vi.mocked(chooseOutputDirectory)
      .mockResolvedValueOnce('D:\\Downloads')
      .mockResolvedValueOnce('');
    renderSettings();
    fireEvent.click(preferences().getByRole('button', { name: '选择下载目录' }));
    await waitFor(() =>
      expect(preferences().getByRole('textbox', { name: '默认下载目录' })).toHaveValue(
        'D:\\Downloads',
      ),
    );
    fireEvent.click(preferences().getByRole('button', { name: '选择下载目录' }));
    await waitFor(() => expect(chooseOutputDirectory).toHaveBeenCalledTimes(2));
    expect(preferences().getByRole('textbox', { name: '默认下载目录' })).toHaveValue(
      'D:\\Downloads',
    );
  });
  it('restores the executable data download default without saving an absolute override', async () => {
    vi.mocked(updateGeneral)
      .mockClear()
      .mockResolvedValue({ ...bootstrap.settings, revision: 2 });
    renderSettings({ output_directory: 'D:\\Custom' });
    const directory = preferences().getByRole('textbox', { name: '默认下载目录' });
    expect(directory).toHaveAttribute('placeholder', 'D:\\data\\downloads');
    fireEvent.change(directory, { target: { value: 'D:\\Custom' } });
    fireEvent.click(preferences().getByRole('button', { name: '恢复默认' }));
    expect(directory).toHaveValue('');
    fireEvent.click(await screen.findByLabelText('保存偏好'));
    await waitFor(() =>
      expect(updateGeneral).toHaveBeenCalledWith({
        theme_mode: ThemeMode.ThemeSystem,
        max_concurrent_notes: 4,
        output_directory: '',
        expected_revision: 1,
      }),
    );
  });
  it('undoes unsaved preferences and the theme preview', async () => {
    renderSettings();
    fireEvent.click(preferences().getByRole('radio', { name: /深色/ }));
    fireEvent.change(preferences().getByRole('textbox', { name: '默认下载目录' }), {
      target: { value: 'D:\\Temporary' },
    });
    fireEvent.click(await screen.findByLabelText('撤销'));
    expect(document.documentElement.dataset.theme).toBe('light');
    expect(preferences().getByRole('textbox', { name: '默认下载目录' })).toHaveValue('');
    await waitFor(() =>
      expect(screen.queryByRole('region', { name: '保存设置' })).not.toBeInTheDocument(),
    );
    expect(updateGeneral).not.toHaveBeenCalled();
  });
  it('uses the saved revision when preferences are edited again', async () => {
    vi.mocked(updateGeneral)
      .mockResolvedValueOnce({ ...bootstrap.settings, output_directory: 'D:\\First', revision: 2 })
      .mockResolvedValueOnce({
        ...bootstrap.settings,
        output_directory: 'D:\\Second',
        revision: 3,
      });
    renderSettings();
    const directory = preferences().getByRole('textbox', { name: '默认下载目录' });
    fireEvent.change(directory, { target: { value: 'D:\\First' } });
    fireEvent.click(await screen.findByLabelText('保存偏好'));
    await waitFor(() =>
      expect(screen.queryByRole('region', { name: '保存设置' })).not.toBeInTheDocument(),
    );
    fireEvent.change(directory, { target: { value: 'D:\\Second' } });
    fireEvent.click(await screen.findByLabelText('保存偏好'));
    await waitFor(() =>
      expect(updateGeneral).toHaveBeenLastCalledWith({
        theme_mode: ThemeMode.ThemeSystem,
        max_concurrent_notes: 4,
        output_directory: 'D:\\Second',
        expected_revision: 2,
      }),
    );
  });
  it('shows native thumbnail outcomes and runtime scope', async () => {
    const diagnostics: VideoThumbnailDiagnostics = {
      ...thumbnailDiagnostics,
      session: {
        ...thumbnailSummary,
        attempts: 1,
        native_attempts: 1,
        native_successes: 1,
        recent: [
          {
            id: 'native-1',
            at_ms: 1,
            container: 'mp4',
            preferred_provider: 'pure_go',
            final_provider: 'pure_go',
            status: 'native_success',
            fallback_reason: '',
            native_duration_ms: 4,
            ffmpeg_duration_ms: 0,
            total_duration_ms: 4,
            output_bytes: 100,
            native_attempted: true,
            native_succeeded: true,
            ffmpeg_attempted: false,
            ffmpeg_succeeded: false,
          },
        ],
      },
    };
    renderSettings({}, '/settings?tab=monitoring', diagnostics);
    expect(await screen.findByText('视频缩略图诊断')).toBeInTheDocument();
    expect(await screen.findByText('MP4')).toBeInTheDocument();
    expect(screen.getAllByText('原生成功').length).toBeGreaterThan(0);
    expect(screen.getAllByText('视频缩略图诊断')).toHaveLength(1);
  });
  it('shows a validation message instead of saving an invalid concurrency value', async () => {
    renderSettings();
    fireEvent.change(preferences().getByRole('spinbutton', { name: '同时下载的笔记数' }), {
      target: { value: '' },
    });
    fireEvent.click(await screen.findByLabelText('保存偏好'));
    expect(await screen.findByText('请输入 1–32 之间的整数')).toBeInTheDocument();
    expect(updateGeneral).not.toHaveBeenCalled();
  });
});

import { render, screen, fireEvent, waitFor, within } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { describe, expect, it, vi } from 'vitest';
import { Profile, ThemeMode, type Bootstrap, type General } from '@/shared/contracts';
import { RuntimeState } from '../../../bindings/github.com/cry5tallize/xhs_spider_desktop/internal/bridge/dto/models';
import { BootstrapContext, bootstrapKey } from '@/app/bootstrap-context';
import { ThemeProvider } from '@/app/theme/ThemeProvider';
import { MemoryRouter } from 'react-router';
import { fixtureCacheSnapshot } from '@/test/fixtures';
import { Component } from './route';
import { chooseOutputDirectory, updateGeneral, getCacheSnapshot } from './api';

vi.mock('./api', () => ({
  chooseOutputDirectory: vi.fn(),
  updateGeneral: vi.fn(),
  getCacheSnapshot: vi.fn(),
}));

const bootstrap: Bootstrap = {
  name: 'XHS Desktop',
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
const preferences = () => within(document.getElementById('settings-preferences')!);

function renderSettings(overrides: Partial<General> = {}) {
  vi.mocked(getCacheSnapshot).mockResolvedValue(fixtureCacheSnapshot);
  const configured = { ...bootstrap, settings: { ...bootstrap.settings, ...overrides } };
  const client = new QueryClient({ defaultOptions: { mutations: { retry: false } } });
  client.setQueryData(bootstrapKey, configured);
  render(
    <QueryClientProvider client={client}>
      <BootstrapContext value={configured}>
        <ThemeProvider mode={configured.settings.theme_mode}>
          <MemoryRouter>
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
    renderSettings();
    await screen.findByText('用户列表页面');
    vi.mocked(getCacheSnapshot).mockRejectedValueOnce(new Error('指标暂时不可用'));
    fireEvent.click(screen.getByLabelText('刷新缓存指标'));
    await screen.findByText('刷新失败，保留上次采样');
    expect(screen.getByText('用户列表页面')).toBeInTheDocument();
    expect(screen.getByText('指标暂时不可用')).toBeInTheDocument();
  });
  it('shows unified cache metrics and refreshes without saving preferences', async () => {
    renderSettings();
    await screen.findByText('用户列表页面');
    expect(screen.getByText('缓存与运行指标')).toBeInTheDocument();
    expect(screen.getByText('收藏笔记')).toBeInTheDocument();
    expect(screen.getAllByText('50.0%')).toHaveLength(3);
    expect(getCacheSnapshot).toHaveBeenCalledTimes(1);
    fireEvent.click(screen.getByLabelText('刷新缓存指标'));
    await waitFor(() => expect(getCacheSnapshot).toHaveBeenCalledTimes(2));
    expect(updateGeneral).not.toHaveBeenCalled();
    expect(screen.queryByRole('region', { name: '保存设置' })).not.toBeInTheDocument();
  });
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

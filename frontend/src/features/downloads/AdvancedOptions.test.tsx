import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { Drawer } from 'antd';
import { describe, expect, it, vi } from 'vitest';
import { ThemeProvider } from '@/app/theme/ThemeProvider';
import { ThemeMode, VideoMode, ImageMode, type DownloadConfig } from '@/shared/contracts';
import { fixtureCatalog, fixtureDownloadConfig } from '@/test/fixtures';
import { AdvancedOptions } from './AdvancedOptions';
import { initialDownloadConfig } from './selection';

vi.mock('./api', () => ({ getMediaCandidates: vi.fn(async () => fixtureCatalog) }));

function renderOptions(config = initialDownloadConfig(fixtureDownloadConfig()), batch = false) {
  const onApply = vi.fn();
  const onClose = vi.fn();
  render(
    <QueryClientProvider
      client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
    >
      <ThemeProvider mode={ThemeMode.ThemeLight}>
        <div id="workspace-popups" />
        <Drawer open title="下载笔记">
          <AdvancedOptions
            open
            onClose={onClose}
            config={config}
            snapshotID="snapshot"
            batch={batch}
            onApply={onApply}
          />
        </Drawer>
      </ThemeProvider>
    </QueryClientProvider>,
  );
  return { onApply, onClose };
}

async function choose(label: string, option: string) {
  fireEvent.mouseDown(screen.getByRole('combobox', { name: label }));
  fireEvent.click(
    await screen.findByText(option, {
      selector:
        '.ant-select-dropdown:not(.ant-select-dropdown-hidden) .ant-select-item-option-content',
    }),
  );
}

describe('advanced download options', () => {
  it('retains independent motion settings and applies selected video/image strategies', async () => {
    const config = initialDownloadConfig(fixtureDownloadConfig());
    const { onApply, onClose } = renderOptions(config);
    await choose('主视频策略', '每种编码保存一个最佳版本');
    await choose('图片变体', '每张图片保存全部版本');
    fireEvent.click(screen.getByRole('button', { name: '应用选项' }));
    await waitFor(() => expect(onApply).toHaveBeenCalled());
    const next = onApply.mock.calls[0][0] as DownloadConfig;
    expect(next.selection.video.mode).toBe(VideoMode.VideoPerCodec);
    expect(next.selection.images.mode).toBe(ImageMode.ImageAll);
    expect(next.selection.motion).toEqual(config.selection.motion);
    expect(next.execution).toEqual(config.execution);
    expect(next.naming).toEqual(config.naming);
    expect(onClose).toHaveBeenCalledOnce();
  });

  it('searches actual media candidate labels, not opaque IDs', async () => {
    const { onApply } = renderOptions();
    fireEvent.click(screen.getByText('实况动态规格', { exact: true }));
    await choose('实况动态策略', '自选视频版本');
    const search = await screen.findByRole('combobox', { name: '实况视频候选' });
    fireEvent.change(search, { target: { value: 'EF4' } });
    const option = await screen.findByText(/LivePhoto 1 · EF4/, {
      selector: '.ant-select-item-option-content',
    });
    fireEvent.click(option);
    fireEvent.click(screen.getByRole('button', { name: '应用选项' }));
    await waitFor(() => expect(onApply).toHaveBeenCalled());
    expect(onApply.mock.calls[0][0].selection.motion.candidate_ids).toEqual(['motion']);
  }, 15000);

  it('restores both mounted and unopened settings before applying', async () => {
    const config = initialDownloadConfig(fixtureDownloadConfig());
    const { onApply } = renderOptions(config);
    await choose('图片变体', '每张图片保存全部版本');
    fireEvent.click(screen.getByRole('button', { name: '已有文件与下载历史' }));
    await choose('已有文件', '跳过已有文件');
    fireEvent.click(screen.getByRole('button', { name: '恢复本次设置' }));
    fireEvent.click(screen.getByRole('button', { name: '应用选项' }));
    await waitFor(() => expect(onApply).toHaveBeenCalledWith(config));
  }, 15000);

  it('keeps legacy defaults readable and disables single-note candidate modes in batches', async () => {
    const config = initialDownloadConfig(fixtureDownloadConfig());
    config.selection.video.mode = VideoMode.VideoDefault;
    renderOptions(config, true);
    expect(screen.getByText('平台默认版本')).toBeInTheDocument();
    fireEvent.mouseDown(screen.getByRole('combobox', { name: '主视频策略' }));
    const option = await screen.findByText('自选视频版本', {
      selector: '.ant-select-item-option-content',
    });
    expect(option.closest('.ant-select-item-option')).toHaveAttribute('aria-disabled', 'true');
  });
});

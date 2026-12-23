import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ThemeProvider } from '@/app/theme/ThemeProvider';
import {
  ThemeMode,
  DownloadState,
  ItemState,
  MediaKind,
  type DownloadTask,
  type DownloadItem,
} from '@/shared/contracts';
import { TaskDrawer } from './TaskDrawer';
import {
  getDownloadTask,
  getDownloadPreview,
  listDownloadItems,
  resumeDownload,
  openDownloadDirectory,
} from './api';
import { progressStore } from './progress-store';
vi.mock('./api', () => ({
  getDownloadTask: vi.fn(),
  getDownloadPreview: vi.fn(),
  listDownloadItems: vi.fn(),
  pauseDownload: vi.fn(),
  resumeDownload: vi.fn(),
  retryDownload: vi.fn(),
  openDownloadDirectory: vi.fn(),
  downloadMediaURL: (_task: string, id: string) => '/saved/' + id,
  openDownloadFile: vi.fn(),
}));
const task = {
  id: 'task',
  state: DownloadState.Paused,
  title: '预览笔记',
  author_id: '',
  author_name: '作者',
  account_id: '',
  planned_items: 2,
  successful_items: 1,
  skipped_items: 0,
  failed_items: 1,
  fulfilled_items: 1,
  completed_bytes: 1024,
  transferred_bytes: 1024,
  config: { output: { directory: 'D:/Downloads' } },
  relative_directory: 'note',
  revision: 1,
  updated_at_ms: 1,
  live_pairs: null,
  failure: null,
} as DownloadTask;
const item = {
  id: 'image',
  kind: MediaKind.MediaImage,
  state: ItemState.ItemSucceeded,
  result: { relative_path: 'photo.jpg', bytes: 1024 },
  representation: {},
  failure: null,
} as DownloadItem;
function renderDrawer() {
  render(
    <QueryClientProvider
      client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
    >
      <ThemeProvider mode={ThemeMode.ThemeDark}>
        <MemoryRouter>
          <TaskDrawer id="task" onClose={() => undefined} />
        </MemoryRouter>
      </ThemeProvider>
    </QueryClientProvider>,
  );
}
beforeEach(() => {
  progressStore.reset();
  vi.mocked(getDownloadTask).mockResolvedValue(task);
  vi.mocked(listDownloadItems).mockResolvedValue([item]);
  vi.mocked(getDownloadPreview).mockResolvedValue(
    {} as Awaited<ReturnType<typeof getDownloadPreview>>,
  );
  vi.mocked(resumeDownload).mockResolvedValue({
    id: task.id,
    planned_items: 2,
    successful_items: 1,
    skipped_items: 0,
    failed_items: 0,
    fulfilled_items: 1,
    completed_bytes: 1024,
    transferred_bytes: 1024,
    current_item_id: '',
    current_sequence: 0,
    current_bytes: 0,
    current_total: null,
    failure: null,
    started_at_ms: null,
    finished_at_ms: null,
    updated_at_ms: 2,
    state: DownloadState.Queued,
    revision: 2,
  });
  vi.mocked(openDownloadDirectory).mockResolvedValue(undefined);
});
describe('download preview drawer', () => {
  it('keeps media, file navigation and task recovery accessible in one drawer', async () => {
    renderDrawer();
    expect(await screen.findByRole('heading', { name: '预览笔记' })).toBeInTheDocument();
    expect(screen.getByRole('img', { name: '已保存图片' })).toHaveAttribute('src', '/saved/image');
    expect(screen.getByLabelText('预览文件导航')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: /继续下载/ }));
    await waitFor(() => expect(resumeDownload).toHaveBeenCalledWith('task'));
    expect(await screen.findByRole('button', { name: /暂停下载/ })).toBeInTheDocument();
    expect(screen.getByRole('heading', { name: '预览笔记' })).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: /打开文件夹/ }));
    await waitFor(() => expect(openDownloadDirectory).toHaveBeenCalledWith('task'));
    fireEvent.click(screen.getByRole('tab', { name: /文件明细/ }));
    expect(await screen.findByLabelText('下载文件明细')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: '预览文件：image' }));
    expect(await screen.findByRole('img', { name: '已保存图片' })).toBeInTheDocument();
  });
  it('provides retry when task contents cannot load', async () => {
    vi.mocked(listDownloadItems).mockRejectedValueOnce(new Error('读取失败'));
    renderDrawer();
    await screen.findByText('无法加载任务');
    fireEvent.click(screen.getByRole('button', { name: /重试/ }));
    expect(await screen.findByRole('heading', { name: '预览笔记' })).toBeInTheDocument();
  });
});

import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MemoryRouter, Route, Routes } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ThemeProvider } from '@/app/theme/ThemeProvider';
import {
  LibraryMediaFilter,
  MediaKind,
  Platform,
  ThemeMode,
  type LibraryAuthor,
  type LibraryFacets,
  type LibraryItem,
  type LibraryPage,
} from '@/shared/contracts';
import { Component } from './route';
import { getLibraryAuthor, listLibraryAuthors, listLibraryItems, openDownloadFile } from './api';

vi.mock('./api', () => ({
  listLibraryItems: vi.fn(),
  listLibraryAuthors: vi.fn(),
  getLibraryAuthor: vi.fn(),
  openDownloadFile: vi.fn(async () => undefined),
  openDownloadDirectory: vi.fn(async () => undefined),
  openAuthorProfile: vi.fn(async () => undefined),
  downloadMediaURL: (task: string, id: string, thumb?: boolean) =>
    '/media/' + task + '/' + id + (thumb ? '?thumb=1' : ''),
}));

const at = 1_791_000_000_000;
const facets = (overrides: Partial<LibraryFacets> = {}): LibraryFacets => ({
  files: 2,
  images: 1,
  videos: 1,
  motions: 0,
  documents: 0,
  authors: 1,
  bytes: 4096,
  ...overrides,
});

function item(id: string, overrides: Partial<LibraryItem> = {}): LibraryItem {
  return {
    id,
    task_id: 'task-' + id,
    note_id: 'note-' + id,
    snapshot_id: 'snapshot-' + id,
    title: '海边的清晨',
    author_id: 'author-a',
    author_name: '作者A',
    author_avatar: '',
    platform: Platform.XHS,
    kind: MediaKind.MediaImage,
    relative_path: '海边/' + id + '.webp',
    absolute_path: 'D:/downloads/海边/' + id + '.webp',
    bytes: 1024,
    width: 1080,
    height: 1440,
    format: 'webp',
    codec_group: '',
    image_index: null,
    cover_url: '',
    sequence: 1,
    downloaded_at_ms: at,
    completed_at_ms: at,
    ...overrides,
  };
}

function page(
  items: LibraryItem[],
  overrides: Partial<LibraryPage> & { next?: LibraryPage['next'] } = {},
): LibraryPage {
  return {
    items,
    has_more: false,
    next: { rank: 0, sequence: 0, id: '' },
    total: items.length,
    bytes: 4096,
    authors: 1,
    facets: facets(),
    ...overrides,
  };
}

function author(id: string, name: string): LibraryAuthor {
  return {
    id,
    name,
    avatar_url: '',
    platform: Platform.XHS,
    files: 3,
    notes: 2,
    images: 2,
    videos: 1,
    motions: 0,
    documents: 0,
    bytes: 4096,
    last_at_ms: at,
    cover_file_id: 'file-1',
    cover_task_id: 'task-file-1',
  };
}

function renderLibrary() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <ThemeProvider mode={ThemeMode.ThemeLight}>
        <MemoryRouter initialEntries={['/library']}>
          <Routes>
            <Route path="/library" element={<Component />} />
            <Route path="/notes" element={<div>笔记库页面</div>} />
            <Route path="/downloads" element={<div>下载任务页面</div>} />
          </Routes>
        </MemoryRouter>
      </ThemeProvider>
    </QueryClientProvider>,
  );
  return client;
}

function firstPage() {
  return page(
    [
      item('file-1', { title: '海边的清晨' }),
      item('file-2', {
        title: '山路上的风景',
        kind: MediaKind.MediaVideo,
        width: 1920,
        height: 1080,
        bytes: 3072,
      }),
    ],
    { facets: facets() },
  );
}

beforeEach(() => {
  vi.mocked(listLibraryItems).mockReset();
  vi.mocked(listLibraryAuthors).mockReset();
  vi.mocked(getLibraryAuthor).mockReset();
  vi.mocked(openDownloadFile).mockClear();
  vi.mocked(listLibraryItems).mockResolvedValue(firstPage());
  vi.mocked(listLibraryAuthors).mockResolvedValue({
    items: [author('author-a', '作者A'), author('author-b', '作者B')],
    has_more: false,
    next: { rank: 0, sequence: 0, id: '' },
    total: 2,
  });
  vi.mocked(getLibraryAuthor).mockResolvedValue(author('author-a', '作者A'));
});

describe('local file space', () => {
  it('browses the waterfall and moves through the viewer with the keyboard', async () => {
    renderLibrary();
    expect(await screen.findByText('2 个文件')).toBeInTheDocument();
    fireEvent.click(await screen.findByLabelText(/预览文件：海边的清晨/));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText('1 / 2')).toBeInTheDocument();

    fireEvent.keyDown(window, { key: 'ArrowRight' });
    expect(await within(dialog).findByText('2 / 2')).toBeInTheDocument();
    expect(within(dialog).getByText('山路上的风景')).toBeInTheDocument();

    fireEvent.click(within(dialog).getByRole('button', { name: /系统打开/ }));
    await waitFor(() => expect(openDownloadFile).toHaveBeenCalledWith('task-file-2', 'file-2'));
  });

  it('enters a local author space and queries only that author', async () => {
    renderLibrary();
    fireEvent.click(await screen.findByRole('radio', { name: '本地作者' }));
    const card = await screen.findByLabelText('打开本地作者空间：作者A');
    expect(screen.getByText('2 位本地作者')).toBeInTheDocument();
    fireEvent.click(card);

    expect(await screen.findByRole('heading', { name: '作者A' })).toBeInTheDocument();
    await waitFor(() =>
      expect(vi.mocked(listLibraryItems)).toHaveBeenLastCalledWith(
        expect.objectContaining({ author_id: 'author-a' }),
        expect.anything(),
      ),
    );
    expect(vi.mocked(getLibraryAuthor)).toHaveBeenCalledWith('author-a', expect.anything());
  });

  it('filters the gallery by media type and searches the whole library', async () => {
    renderLibrary();
    await screen.findByLabelText(/预览文件：海边的清晨/);
    fireEvent.click(screen.getByRole('button', { name: '图片' }));
    await waitFor(() =>
      expect(vi.mocked(listLibraryItems)).toHaveBeenLastCalledWith(
        expect.objectContaining({ media: LibraryMediaFilter.FilterImages }),
        expect.anything(),
      ),
    );

    fireEvent.change(screen.getByLabelText('搜索本地文件'), { target: { value: '海' } });
    await waitFor(
      () =>
        expect(vi.mocked(listLibraryItems)).toHaveBeenLastCalledWith(
          expect.objectContaining({ search: '海', media: LibraryMediaFilter.FilterImages }),
          expect.anything(),
        ),
      { timeout: 2500 },
    );
  });

  it('loads the next cursor page without dropping the first page', async () => {
    vi.mocked(listLibraryItems).mockImplementation(async (input) =>
      input.after.id === ''
        ? page([item('file-1', { title: '第一页文件' })], {
            has_more: true,
            next: { rank: -at, sequence: 1, id: 'file-1' },
            total: 2,
            facets: facets({ files: 2 }),
          })
        : page([item('file-2', { title: '第二页文件' })], { total: 2, facets: facets() }),
    );
    renderLibrary();
    fireEvent.click(await screen.findByRole('button', { name: '加载更多文件' }));
    expect(await screen.findByText('第二页文件')).toBeInTheDocument();
    expect(screen.getByText('第一页文件')).toBeInTheDocument();
    expect(vi.mocked(listLibraryItems)).toHaveBeenLastCalledWith(
      expect.objectContaining({ after: { rank: -at, sequence: 1, id: 'file-1' } }),
      expect.anything(),
    );
  });

  it('offers a way to create downloads when the local library is empty', async () => {
    vi.mocked(listLibraryItems).mockResolvedValue(
      page([], {
        total: 0,
        bytes: 0,
        authors: 0,
        facets: facets({ files: 0, images: 0, videos: 0, authors: 0, bytes: 0 }),
      }),
    );
    renderLibrary();
    expect(await screen.findByText('本地空间还是空的')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: /去选择下载/ }));
    expect(await screen.findByText('笔记库页面')).toBeInTheDocument();
  });
});

import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MemoryRouter, Route, Routes } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ThemeProvider } from '@/app/theme/ThemeProvider';
import {
  LibraryMediaFilter,
  LibraryWorkKind,
  MediaKind,
  Platform,
  ThemeMode,
  type LibraryAuthor,
  type LibraryMedia,
  type LibraryPage,
  type LibraryWork,
} from '@/shared/contracts';
import { Component } from './route';
import { getLibraryAuthor, listLibraryAuthors, listLibraryWorks, openDownloadFile } from './api';

vi.mock('./api', () => ({
  listLibraryWorks: vi.fn(),
  listLibraryAuthors: vi.fn(),
  getLibraryAuthor: vi.fn(),
  openDownloadFile: vi.fn(async () => undefined),
  openDownloadDirectory: vi.fn(async () => undefined),
  openAuthorProfile: vi.fn(async () => undefined),
  downloadMediaURL: (task: string, id: string, thumb?: boolean) =>
    '/media/' + task + '/' + id + (thumb ? '?thumb=1' : ''),
}));

const at = 1_791_000_000_000;

function imageMedia(note: string, id: string, overrides: Partial<LibraryMedia> = {}): LibraryMedia {
  return {
    id,
    task_id: 'task-' + note,
    kind: MediaKind.MediaImage,
    relative_path: note + '/' + id + '.webp',
    absolute_path: 'D:/downloads/' + note + '/' + id + '.webp',
    bytes: 1024,
    width: 1080,
    height: 1440,
    format: 'webp',
    codec_group: '',
    image_index: 0,
    sequence: 1,
    downloaded_at_ms: at,
    ...overrides,
  };
}

function videoMedia(note: string, id: string): LibraryMedia {
  return {
    id,
    task_id: 'task-' + note,
    kind: MediaKind.MediaVideo,
    relative_path: note + '/' + id + '.mp4',
    absolute_path: 'D:/downloads/' + note + '/' + id + '.mp4',
    bytes: 8192,
    width: 1920,
    height: 1080,
    format: 'mp4',
    codec_group: 'h264',
    image_index: null,
    sequence: 1,
    downloaded_at_ms: at,
  };
}

function makeWork(
  noteID: string,
  title: string,
  media: LibraryMedia[],
  overrides: Partial<LibraryWork> = {},
): LibraryWork {
  const imageCount = media.filter((item) => item.kind === MediaKind.MediaImage).length;
  const videoCount = media.filter((item) => item.kind === MediaKind.MediaVideo).length;
  const motionCount = media.filter((item) => item.kind === MediaKind.MediaMotion).length;
  const kind =
    videoCount > 0
      ? LibraryWorkKind.WorkVideo
      : motionCount > 0
        ? LibraryWorkKind.WorkMotion
        : LibraryWorkKind.WorkImages;
  return {
    note_id: noteID,
    title,
    author_id: 'author-a',
    author_name: '作者A',
    author_avatar: '',
    platform: Platform.XHS,
    kind,
    cover_url: '',
    cover_media_id: media.find((item) => item.kind === MediaKind.MediaImage)?.id || '',
    downloaded_at_ms: at,
    media_count: media.length,
    image_count: imageCount,
    video_count: videoCount,
    motion_count: motionCount,
    bytes: media.reduce((sum, item) => sum + item.bytes, 0),
    media,
    ...overrides,
  };
}

function page(
  items: LibraryWork[],
  overrides: Partial<LibraryPage> & { next?: LibraryPage['next'] } = {},
): LibraryPage {
  const works = items.length;
  const images = items.filter((item) => item.kind === LibraryWorkKind.WorkImages).length;
  const videos = items.filter((item) => item.kind === LibraryWorkKind.WorkVideo).length;
  const motions = items.filter((item) => item.kind === LibraryWorkKind.WorkMotion).length;
  return {
    items,
    has_more: false,
    next: { rank: 0, sequence: 0, id: '' },
    total: works,
    bytes: items.reduce((sum, item) => sum + item.bytes, 0),
    authors: 1,
    facets: { works, images, videos, motions },
    ...overrides,
  };
}

function author(id: string, name: string, overrides: Partial<LibraryAuthor> = {}): LibraryAuthor {
  return {
    id,
    name,
    avatar_url: '',
    platform: Platform.XHS,
    works: 2,
    images: 3,
    videos: 1,
    motions: 0,
    bytes: 4096,
    last_at_ms: at,
    cover_file_id: 'a1',
    cover_task_id: 'task-note-a',
    ...overrides,
  };
}

const imageWork = makeWork('note-a', '海边的清晨', [
  imageMedia('note-a', 'a1', { width: 900, height: 1600, image_index: 0 }),
  imageMedia('note-a', 'a2', { width: 900, height: 1200, image_index: 1, sequence: 2 }),
]);
const videoWork = makeWork(
  'note-b',
  '山路上的风景',
  [videoMedia('note-b', 'b1'), imageMedia('note-b', 'b2', { width: 1920, height: 1080 })],
  { author_id: 'author-b', author_name: '作者B', platform: Platform.Kuaishou },
);

function firstPage() {
  return page([imageWork, videoWork], {
    facets: { works: 2, images: 1, videos: 1, motions: 0 },
  });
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

beforeEach(() => {
  vi.spyOn(HTMLMediaElement.prototype, 'play').mockResolvedValue();
  vi.spyOn(HTMLMediaElement.prototype, 'pause').mockImplementation(() => undefined);
  Element.prototype.scrollTo = vi.fn();
  vi.mocked(listLibraryWorks).mockReset();
  vi.mocked(listLibraryAuthors).mockReset();
  vi.mocked(getLibraryAuthor).mockReset();
  vi.mocked(openDownloadFile).mockClear();
  vi.mocked(listLibraryWorks).mockResolvedValue(firstPage());
  vi.mocked(listLibraryAuthors).mockResolvedValue({
    items: [author('author-a', '作者A'), author('author-b', '作者B')],
    has_more: false,
    next: { rank: 0, sequence: 0, id: '' },
    total: 2,
  });
  vi.mocked(getLibraryAuthor).mockResolvedValue(author('author-a', '作者A'));
});

describe('local work space', () => {
  it('browses images horizontally and works vertically with only one active player', async () => {
    renderLibrary();
    await screen.findByText('2 个作品');
    fireEvent.click(screen.getByText('沉浸浏览'));
    const feed = await screen.findByRole('region', { name: '沉浸浏览' });
    expect(within(feed).getByRole('heading', { name: '海边的清晨' })).toBeInTheDocument();
    expect(feed.querySelector('.library-viewer-image')).toHaveAttribute(
      'src',
      '/media/task-note-a/a1',
    );
    fireEvent.keyDown(within(feed).getByLabelText('作品流：上下切换作品，左右切换图片'), {
      key: 'ArrowRight',
    });
    expect(feed.querySelector('.library-viewer-image')).toHaveAttribute(
      'src',
      '/media/task-note-a/a2',
    );
    fireEvent.click(within(feed).getByRole('button', { name: '下一个作品' }));
    expect(within(feed).getByRole('heading', { name: '山路上的风景' })).toBeInTheDocument();
    expect(feed.querySelectorAll('video')).toHaveLength(1);
    expect(feed.querySelector('video')?.muted).toBe(true);
    fireEvent.click(within(feed).getByRole('button', { name: '开启声音' }));
    expect(feed.querySelector('video')?.muted).toBe(false);
    fireEvent.keyDown(within(feed).getByRole('button', { name: '上一个作品' }), { key: 'ArrowUp' });
    expect(feed.querySelectorAll('video')).toHaveLength(0);
    expect(HTMLMediaElement.prototype.pause).toHaveBeenCalled();
  });
  it('renders one card per note with originals and the native 9:16 aspect', async () => {
    renderLibrary();
    expect(await screen.findByText('2 个作品')).toBeInTheDocument();
    const previews = await screen.findAllByLabelText(/预览作品：/);
    expect(previews).toHaveLength(2);

    const mediaBox = previews[0].querySelector<HTMLElement>('.library-card-media');
    expect(mediaBox?.style.aspectRatio).toBe('0.5625');
    const cover = previews[0].querySelector('img');
    expect(cover).toHaveAttribute('src', '/media/task-note-a/a1');
    expect(cover?.getAttribute('src')).not.toContain('thumb');

    fireEvent.click(previews[0]);
    const dialog = await screen.findByRole('dialog');
    expect(dialog.querySelector('.library-viewer-stage-foot')).toHaveTextContent('1 / 2');
    fireEvent.click(within(dialog).getByLabelText('图片 2'));
    await waitFor(() =>
      expect(dialog.querySelector('.library-viewer-stage-foot')).toHaveTextContent('2 / 2'),
    );
    fireEvent.click(within(dialog).getByRole('button', { name: /系统打开/ }));
    await waitFor(() => expect(openDownloadFile).toHaveBeenCalledWith('task-note-a', 'a2'));
  });

  it('moves between media with arrows and between works with the work navigator', async () => {
    renderLibrary();
    fireEvent.click(await screen.findByLabelText('预览作品：海边的清晨'));
    const dialog = await screen.findByRole('dialog');
    fireEvent.keyDown(window, { key: 'ArrowRight' });
    await waitFor(() =>
      expect(dialog.querySelector('.library-viewer-stage-foot')).toHaveTextContent('2 / 2'),
    );

    fireEvent.click(within(dialog).getByRole('button', { name: /下一个作品/ }));
    expect(await within(dialog).findByText('山路上的风景')).toBeInTheDocument();
    expect(dialog.querySelector('.library-viewer-stage-foot')).toHaveTextContent('1 / 2');
  });

  it('enters a local author space and queries only that author', async () => {
    renderLibrary();
    fireEvent.click(await screen.findByRole('radio', { name: '本地作者' }));
    const card = await screen.findByLabelText('打开本地作者空间：作者A');
    expect(screen.getByText('2 位本地作者')).toBeInTheDocument();
    fireEvent.click(card);

    expect(await screen.findByRole('heading', { name: '作者A' })).toBeInTheDocument();
    await waitFor(() =>
      expect(vi.mocked(listLibraryWorks)).toHaveBeenLastCalledWith(
        expect.objectContaining({ author_id: 'author-a' }),
        expect.anything(),
      ),
    );
    expect(vi.mocked(getLibraryAuthor)).toHaveBeenCalledWith('author-a', expect.anything());
  });

  it('filters by work type and searches the whole library', async () => {
    renderLibrary();
    await screen.findByLabelText('预览作品：海边的清晨');
    fireEvent.click(screen.getByRole('button', { name: '图片' }));
    await waitFor(() =>
      expect(vi.mocked(listLibraryWorks)).toHaveBeenLastCalledWith(
        expect.objectContaining({ media: LibraryMediaFilter.FilterImages }),
        expect.anything(),
      ),
    );

    fireEvent.change(screen.getByLabelText('搜索本地作品'), { target: { value: '海' } });
    await waitFor(
      () =>
        expect(vi.mocked(listLibraryWorks)).toHaveBeenLastCalledWith(
          expect.objectContaining({ search: '海', media: LibraryMediaFilter.FilterImages }),
          expect.anything(),
        ),
      { timeout: 2500 },
    );
  });

  it('loads the next work cursor page without dropping the first page', async () => {
    vi.mocked(listLibraryWorks).mockImplementation(async (input) =>
      input.after.id === ''
        ? page([imageWork], {
            has_more: true,
            next: { rank: -at, sequence: 0, id: 'note-a' },
            total: 2,
            facets: { works: 2, images: 1, videos: 1, motions: 0 },
          })
        : page([videoWork], { total: 2, facets: { works: 2, images: 1, videos: 1, motions: 0 } }),
    );
    renderLibrary();
    fireEvent.click(await screen.findByRole('button', { name: '加载更多作品' }));
    expect(await screen.findByText('山路上的风景')).toBeInTheDocument();
    expect(screen.getByText('海边的清晨')).toBeInTheDocument();
    expect(vi.mocked(listLibraryWorks)).toHaveBeenLastCalledWith(
      expect.objectContaining({ after: { rank: -at, sequence: 0, id: 'note-a' } }),
      expect.anything(),
    );
  });

  it('offers a way to create downloads when the local library is empty', async () => {
    vi.mocked(listLibraryWorks).mockResolvedValue(
      page([], {
        total: 0,
        bytes: 0,
        authors: 0,
        facets: { works: 0, images: 0, videos: 0, motions: 0 },
      }),
    );
    renderLibrary();
    expect(await screen.findByText('本地空间还是空的')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: /去选择下载/ }));
    expect(await screen.findByText('笔记库页面')).toBeInTheDocument();
  });
});

import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ThemeProvider } from '@/app/theme/ThemeProvider';
import {
  NoteKind,
  Platform,
  ThemeMode,
  LibrarySort,
  LibraryLiveFilter,
  type NoteSummary,
} from '@/shared/contracts';
import { Component } from './library-route';
import { listNotes, resolveNoteSummaries } from './api';
import { libraryState } from './library-state';
import { CreateDownloadDrawer } from '@/features/downloads/CreateDrawer';

vi.mock('./api', () => ({ listNotes: vi.fn(), resolveNoteSummaries: vi.fn() }));
vi.mock('@/shared/bridge', () => ({
  ensureNoteCovers: vi.fn(async () => undefined),
  clearNoteCovers: vi.fn(async () => undefined),
  removeNotes: vi.fn(async () => undefined),
  reparseNotes: vi.fn(async () => ({ items: [] })),
}));
vi.mock('@/features/downloads/CreateDrawer', () => ({ CreateDownloadDrawer: vi.fn(() => null) }));

const note = (id: string, kind = NoteKind.KindImage): NoteSummary => ({
  id,
  platform: Platform.XHS,
  title: id,
  kind,
  raw_kind: '',
  author_id: 'author',
  author_name: '作者',
  author_avatar: '',
  account_id: '',
  description: '',
  has_live_photo: false,
  image_count: 1,
  video_stream_count: 0,
  motion_stream_count: 0,
  cover_url: '',
  published_at_ms: null,
  modified_at_ms: null,
  fetched_at_ms: 1_791_024_000_000,
  snapshot_id: `snapshot-${id}`,
});
const page = (items: NoteSummary[]) => ({
  items,
  has_more: false,
  next_at_ms: 0,
  next_id: '',
  total: items.length,
  facets: {
    all: items.length,
    images: items.filter((n) => n.kind === NoteKind.KindImage).length,
    videos: items.filter((n) => n.kind === NoteKind.KindVideo).length,
    live: 0,
  },
});
function renderLibrary() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  render(
    <QueryClientProvider client={client}>
      <ThemeProvider mode={ThemeMode.ThemeLight}>
        <MemoryRouter initialEntries={['/notes']}>
          <Component />
        </MemoryRouter>
      </ThemeProvider>
    </QueryClientProvider>,
  );
  return client;
}

const getComputedStyle = window.getComputedStyle.bind(window);
beforeEach(() => {
  libraryState.selecting = false;
  libraryState.selection.clear();
  libraryState.pages.clear();
  vi.mocked(listNotes).mockImplementation(async (input) =>
    page(
      [note('图文笔记'), note('视频笔记', NoteKind.KindVideo)].filter(
        (n) => input.kind === NoteKind.KindUnknown || n.kind === input.kind,
      ),
    ),
  );
  vi.mocked(resolveNoteSummaries).mockImplementation(async (ids) => {
    const result = await listNotes({
      limit: 200,
      before_at_ms: 0,
      before_id: '',
      search: '',
      author_id: '',
      kind: NoteKind.KindUnknown,
      live_filter: LibraryLiveFilter.LiveAny,
      sort: LibrarySort.SortFetched,
    });
    return { items: (result.items || []).filter((n) => ids.includes(n.id)), missing_ids: [] };
  });
  // jsdom cannot measure pseudo-elements used by Ant Design's table scrollbar.
  vi.spyOn(window, 'getComputedStyle').mockImplementation((element) => getComputedStyle(element));
});

describe('library download selection', () => {
  it('filters downloaded notes server-side and restores the unfiltered query', async () => {
    renderLibrary();
    await screen.findByRole('button', { name: '图文笔记' });
    fireEvent.click(screen.getByRole('checkbox', { name: '隐藏已下载' }));
    await waitFor(() =>
      expect(listNotes).toHaveBeenLastCalledWith(
        expect.objectContaining({ exclude_downloaded: true, before_id: '' }),
        expect.any(AbortSignal),
      ),
    );
    expect(screen.getByRole('checkbox', { name: '隐藏已下载' })).toBeChecked();
    fireEvent.click(screen.getByRole('checkbox', { name: '隐藏已下载' }));
    expect(screen.getByRole('checkbox', { name: '隐藏已下载' })).not.toBeChecked();
  });
  it('browses cached pages while retaining hidden selection', async () => {
    vi.mocked(listNotes).mockImplementation(async (input) => ({
      ...page([input.before_id ? note('第二页') : note('第一页')]),
      has_more: !input.before_id,
      next_id: 'cursor',
      next_at_ms: 100,
      total: 51,
    }));
    renderLibrary();
    fireEvent.click(screen.getByLabelText('批量选择'));
    fireEvent.click(await screen.findByLabelText('选择笔记：第一页'));
    fireEvent.click(screen.getByLabelText('下一页本地笔记'));
    await screen.findByLabelText('选择笔记：第二页');
    fireEvent.click(screen.getByLabelText('上一页本地笔记'));
    expect(await screen.findByLabelText('选择笔记：第一页')).toBeChecked();
    fireEvent.click(screen.getByLabelText('下一页本地笔记'));
    await screen.findByLabelText('选择笔记：第二页');
    expect(listNotes).toHaveBeenCalledTimes(2);
  });
  it('queries all local records for a typed keyword rather than filtering loaded rows', async () => {
    renderLibrary();
    await screen.findByRole('button', { name: '图文笔记' });
    fireEvent.change(screen.getByLabelText('搜索笔记'), { target: { value: '第二页之外' } });
    await waitFor(() =>
      expect(listNotes).toHaveBeenLastCalledWith(
        expect.objectContaining({ search: '第二页之外' }),
        expect.any(AbortSignal),
      ),
    );
  });
  it('keeps hidden selections when filtering and switching to the table view', async () => {
    renderLibrary();
    fireEvent.click(screen.getByRole('button', { name: /批量选择/ }));
    fireEvent.click(await screen.findByRole('checkbox', { name: '选择笔记：图文笔记' }));
    fireEvent.click(screen.getByRole('button', { name: '视频' }));
    expect(screen.queryByRole('checkbox', { name: '选择笔记：图文笔记' })).not.toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: '列表视图' }));
    fireEvent.click(await screen.findByRole('checkbox', { name: '选择笔记：视频笔记' }));
    fireEvent.click(screen.getByRole('button', { name: /批量下载/ }));
    await waitFor(() =>
      expect(vi.mocked(CreateDownloadDrawer).mock.lastCall?.[0]).toMatchObject({
        open: true,
        batchSnapshotIDs: ['snapshot-图文笔记', 'snapshot-视频笔记'],
      }),
    );
  });

  it('limits select-all to 200 snapshots instead of creating an oversized batch', async () => {
    vi.mocked(listNotes).mockResolvedValue(
      page(Array.from({ length: 201 }, (_, i) => note(`笔记-${i}`))),
    );
    renderLibrary();
    fireEvent.click(screen.getByRole('button', { name: /批量选择/ }));
    await screen.findByLabelText('选择笔记：笔记-200');
    fireEvent.click(screen.getByRole('checkbox', { name: '选择当前结果' }));
    expect(screen.getByLabelText('选择笔记：笔记-200')).toBeDisabled();
    fireEvent.click(screen.getByText('批量下载', { exact: true }));
    await waitFor(() =>
      expect(vi.mocked(CreateDownloadDrawer).mock.lastCall?.[0].batchSnapshotIDs).toHaveLength(200),
    );
  }, 20000);

  it('uses a refreshed snapshot for a selected note', async () => {
    const client = renderLibrary();
    fireEvent.click(screen.getByRole('button', { name: /批量选择/ }));
    fireEvent.click(await screen.findByRole('checkbox', { name: '选择笔记：图文笔记' }));
    vi.mocked(listNotes).mockResolvedValue(
      page([{ ...note('图文笔记'), snapshot_id: 'updated-snapshot' }]),
    );
    await act(async () => {
      await client.invalidateQueries({ queryKey: ['notes'] });
    });
    fireEvent.click(screen.getByRole('button', { name: /批量下载/ }));
    await waitFor(() =>
      expect(vi.mocked(CreateDownloadDrawer).mock.lastCall?.[0]).toMatchObject({
        open: true,
        batchSnapshotIDs: ['updated-snapshot'],
      }),
    );
  });
});

import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MemoryRouter, useLocation } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ThemeProvider } from '@/app/theme/ThemeProvider';
import {
  CollectionItemState,
  CollectionState,
  ThemeMode,
  Platform,
  type SearchPage,
  type SearchCard,
} from '@/shared/contracts';
import { fixtureAccount, fixtureJob, fixtureItem } from '@/test/fixtures';
import { listAccounts } from '@/features/accounts/api';
import { getCollection, getCollectionItems, retryCollection } from '@/features/parsing/api';
import { startSearch, nextSearchPage, prepareSearchNotes, getSearchCacheStats } from './api';
import { Component } from './route';
import { searchWorkspace, defaultDraft } from './state';

vi.mock('./api', () => ({
  startSearch: vi.fn(),
  nextSearchPage: vi.fn(),
  prepareSearchNotes: vi.fn(),
  getSearchCacheStats: vi.fn(),
}));
vi.mock('@/features/accounts/api', () => ({ listAccounts: vi.fn() }));
vi.mock('@/features/parsing/api', () => ({
  getCollection: vi.fn(),
  getCollectionItems: vi.fn(),
  pauseCollection: vi.fn(),
  resumeCollection: vi.fn(),
  retryCollection: vi.fn(),
}));
vi.mock('@/features/parsing/NotePreview', () => ({
  NotePreview: ({ snapshotID }: { snapshotID: string }) => (
    <div data-testid="search-note-preview">{snapshotID}</div>
  ),
}));
vi.mock('@/features/downloads/DownloadPanel', () => ({
  DownloadPanel: ({ snapshotIDs }: { snapshotIDs: string[] }) => (
    <div data-testid="search-download-targets">{snapshotIDs.join(',')}</div>
  ),
}));
const card: SearchCard = {
  id: 'aaaaaaaaaaaaaaaaaaaaaaaa',
  title: '第一条搜索结果',
  kind: 'video',
  cover_url: 'https://cdn.example.test/cover.jpg',
  author_id: 'author',
  author_name: '作者',
  author_avatar: '',
  likes: '1.2万',
};
const second = {
  ...card,
  id: 'bbbbbbbbbbbbbbbbbbbbbbbb',
  title: '第二条搜索结果',
  kind: 'normal',
  likes: '0',
};
const page = (sessionID: string, items: SearchCard[], more = false, number = 1): SearchPage => ({
  platform: Platform.XHS,
  session_id: sessionID,
  page: number,
  items,
  has_more: more,
  warnings: [],
  limit_reason: '',
  cache_hit: false,
  fetched_at_ms: Date.now(),
  expires_at_ms: Date.now() + 30 * 60 * 1000,
  loaded_pages: number,
});

it('restores Douyin search with the matching account and supported sorting', async () => {
  searchWorkspace.platform = Platform.Douyin;
  vi.mocked(listAccounts).mockResolvedValue([
    fixtureAccount,
    { ...fixtureAccount, id: 'douyin-account', platform: Platform.Douyin, name: '抖音账号' },
  ]);
  vi.mocked(startSearch).mockImplementation(async (input) => ({
    ...page(input.request_id, []),
    platform: Platform.Douyin,
  }));
  renderSearch();
  fireEvent.change(screen.getByRole('textbox', { name: '搜索关键词' }), {
    target: { value: '抖音作品' },
  });
  const submit = screen.getByRole('button', { name: /搜索$/ });
  await waitFor(() => expect(submit).not.toBeDisabled());
  fireEvent.click(submit);
  await waitFor(() =>
    expect(startSearch).toHaveBeenCalledWith(
      expect.objectContaining({ account_id: 'douyin-account', keyword: '抖音作品' }),
      expect.anything(),
    ),
  );
  expect(screen.getByRole('combobox', { name: '搜索平台' })).toBeInTheDocument();
});
function renderSearch(
  client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  }),
) {
  const view = render(
    <QueryClientProvider client={client}>
      <ThemeProvider mode={ThemeMode.ThemeLight}>
        <MemoryRouter initialEntries={['/search']}>
          <Component />
          <Location />
        </MemoryRouter>
      </ThemeProvider>
    </QueryClientProvider>,
  );
  return { ...view, client };
}
function Location() {
  const location = useLocation();
  return <span data-testid="location">{location.pathname + location.search}</span>;
}
async function submit() {
  const input = await screen.findByLabelText('搜索关键词');
  await screen.findByText('登录用户 · 默认');
  fireEvent.change(input, { target: { value: '旅行' } });
  fireEvent.submit(input.closest('form')!);
  await screen.findByLabelText('选择搜索笔记：第一条搜索结果');
}
beforeEach(() => {
  searchWorkspace.platform = Platform.XHS;
  searchWorkspace.draft = { ...defaultDraft };
  searchWorkspace.submitted = null;
  searchWorkspace.selected = new Set();
  searchWorkspace.work = null;
  searchWorkspace.prepared.clear();
  searchWorkspace.recent = [];
  searchWorkspace.previousRequest = '';
  searchWorkspace.page = 1;
  searchWorkspace.localHit = false;
  searchWorkspace.localHits = 0;
  searchWorkspace.credentialVersion = 0;
  vi.mocked(listAccounts).mockResolvedValue([fixtureAccount]);
  vi.mocked(startSearch).mockImplementation(async (input) => page(input.request_id, [card]));
  vi.mocked(nextSearchPage).mockResolvedValue(page('unused', [second], false, 2));
  vi.mocked(prepareSearchNotes).mockResolvedValue(fixtureJob);
  vi.mocked(getCollection).mockResolvedValue(fixtureJob);
  vi.mocked(getCollectionItems).mockResolvedValue({
    items: [{ ...fixtureItem, note_id: card.id }],
    has_more: false,
    next_ordinal: 0,
  });
  vi.mocked(getSearchCacheStats).mockResolvedValue({
    algorithm: 'FIFO',
    session_capacity: 8,
    page_capacity: 400,
    ttl_ms: 1800000,
    sessions: { hits: 1, misses: 1, evictions: 0, size: 1, hit_rate: 0.5 },
    pages: { hits: 2, misses: 2, evictions: 0, size: 2, hit_rate: 0.5 },
    capacity_evictions: 0,
    expirations: 0,
    invalidations: 0,
    remote_requests: 2,
    remote_completed: 2,
    remote_failures: 0,
    remote_duration_ms: 1000,
    remote_average_ms: 500,
  });
});
describe('search workbench', () => {
  it('restores the search and an in-flight detail preparation after returning to the page', async () => {
    let resolve!: (job: typeof fixtureJob) => void;
    vi.mocked(prepareSearchNotes).mockImplementationOnce(
      () =>
        new Promise((done) => {
          resolve = done;
        }),
    );
    const view = renderSearch();
    await submit();
    fireEvent.click(screen.getByLabelText('下载搜索笔记：第一条搜索结果'));
    await waitFor(() => expect(prepareSearchNotes).toHaveBeenCalledTimes(1));
    view.unmount();
    resolve(fixtureJob);
    await Promise.resolve();
    renderSearch(view.client);
    expect(await screen.findByTestId('search-download-targets')).toHaveTextContent('snapshot');
    expect(prepareSearchNotes).toHaveBeenCalledTimes(1);
  });
  it('does not search on entry or typing and submits the selected filters explicitly', async () => {
    renderSearch();
    const input = await screen.findByLabelText('搜索关键词');
    await screen.findByText('登录用户 · 默认');
    fireEvent.change(input, { target: { value: '旅行' } });
    fireEvent.click(screen.getByText('视频', { selector: '.ant-segmented-item-label' }));
    expect(startSearch).not.toHaveBeenCalled();
    fireEvent.submit(input.closest('form')!);
    await screen.findByLabelText('选择搜索笔记：第一条搜索结果');
    expect(startSearch).toHaveBeenCalledWith(
      expect.objectContaining({
        keyword: '旅行',
        account_id: fixtureAccount.id,
        kind: 1,
        sort: 'general',
        time: 0,
      }),
      expect.any(AbortSignal),
    );
    expect(prepareSearchNotes).not.toHaveBeenCalled();
    expect(screen.getByLabelText('点赞 1.2万')).toBeInTheDocument();
  });
  it('keeps selection across pages and prepares only selected IDs before downloading', async () => {
    vi.mocked(startSearch).mockImplementation(async (input) =>
      page(input.request_id, [card], true),
    );
    vi.mocked(nextSearchPage).mockImplementation(async (input) =>
      page(input.session_id, [second], false, 2),
    );
    renderSearch();
    await submit();
    fireEvent.click(screen.getByLabelText('选择搜索笔记：第一条搜索结果'));
    fireEvent.click(screen.getByLabelText('下一页搜索结果'));
    fireEvent.click(await screen.findByLabelText('选择搜索笔记：第二条搜索结果'));
    expect(screen.queryByLabelText('选择搜索笔记：第一条搜索结果')).not.toBeInTheDocument();
    expect(screen.getByText('第 2 页')).toBeInTheDocument();
    expect(screen.getByLabelText('下一页搜索结果')).toBeDisabled();
    fireEvent.click(screen.getByLabelText('上一页搜索结果'));
    expect(screen.getByLabelText('选择搜索笔记：第一条搜索结果')).toBeChecked();
    fireEvent.click(screen.getByLabelText('下一页搜索结果'));
    expect(screen.getByLabelText('选择搜索笔记：第二条搜索结果')).toBeChecked();
    expect(nextSearchPage).toHaveBeenCalledTimes(1);
    expect(startSearch).toHaveBeenCalledTimes(1);
    expect(screen.getByText('本地缓存')).toBeInTheDocument();
    fireEvent.click(screen.getByText('下载所选 2 条'));
    await waitFor(() =>
      expect(prepareSearchNotes).toHaveBeenCalledWith(
        expect.objectContaining({
          session_id: vi.mocked(startSearch).mock.calls[0][0].request_id,
          note_ids: [card.id, second.id],
        }),
      ),
    );
    expect(await screen.findByTestId('search-download-targets')).toHaveTextContent('snapshot');
  });
  it('previews a note without removing the grid or changing selection, then downloads its snapshot', async () => {
    renderSearch();
    await submit();
    fireEvent.click(screen.getByLabelText('选择搜索笔记：第一条搜索结果'));
    const grid = document.querySelector('.search-grid');
    fireEvent.click(screen.getByLabelText('预览搜索笔记：第一条搜索结果'));
    expect(await screen.findByTestId('search-note-preview')).toHaveTextContent('snapshot');
    expect(document.querySelector('.search-grid')).toBe(grid);
    expect(screen.getByLabelText('选择搜索笔记：第一条搜索结果')).toBeChecked();
    fireEvent.click(screen.getByText('下载这条笔记'));
    expect(await screen.findByTestId('search-download-targets')).toHaveTextContent('snapshot');
    expect(prepareSearchNotes).toHaveBeenCalledTimes(1);
  });
  it('keeps the previous result visible while a new filter search waits and after failure', async () => {
    let reject!: (error: Error) => void;
    renderSearch();
    await submit();
    vi.mocked(startSearch).mockImplementationOnce(
      () =>
        new Promise((_, r) => {
          reject = r;
        }),
    );
    fireEvent.click(screen.getByText('图文', { selector: '.ant-segmented-item-label' }));
    await waitFor(() => expect(startSearch).toHaveBeenCalledTimes(2));
    expect(screen.getByLabelText('预览搜索笔记：第一条搜索结果')).toBeDisabled();
    reject(new Error('搜索暂时不可用'));
    expect(await screen.findByText('搜索暂时不可用')).toBeInTheDocument();
    expect(screen.getByLabelText('选择搜索笔记：第一条搜索结果')).toBeInTheDocument();
    expect(screen.getByText('前次结果 · 1 条')).toBeInTheDocument();
  });
  it('permits completed notes to download after a partial parse failure and offers retry', async () => {
    vi.mocked(startSearch).mockImplementation(async (input) =>
      page(input.request_id, [card, second]),
    );
    vi.mocked(getCollection).mockResolvedValue({
      ...fixtureJob,
      state: CollectionState.Partial,
      completed: 1,
      failed_items: 1,
    });
    vi.mocked(getCollectionItems).mockResolvedValue({
      items: [
        fixtureItem,
        {
          ...fixtureItem,
          id: 'failed',
          note_id: second.id,
          snapshot_id: '',
          state: CollectionItemState.ItemFailed,
          failure: {
            kind: 0,
            message: '此笔记暂时不可访问',
            http_status: 403,
            upstream_code: 0,
            retryable: true,
          },
        },
      ],
      has_more: false,
      next_ordinal: 0,
    });
    renderSearch();
    await submit();
    fireEvent.click(screen.getByLabelText('全选本页搜索结果'));
    fireEvent.click(screen.getByText('下载所选 2 条'));
    expect(await screen.findByTestId('search-download-targets')).toHaveTextContent('snapshot');
    fireEvent.click(screen.getByText('重试失败项'));
    await waitFor(() => expect(retryCollection).toHaveBeenCalledWith(fixtureJob.id));
  });
  it('blocks search without an available account', async () => {
    vi.mocked(listAccounts).mockResolvedValue([]);
    renderSearch();
    await screen.findByText('需要一个可用的搜索账号');
    const input = screen.getByLabelText('搜索关键词');
    fireEvent.change(input, { target: { value: '旅行' } });
    fireEvent.submit(input.closest('form')!);
    expect(startSearch).not.toHaveBeenCalled();
    expect(screen.getByRole('button', { name: /搜\s*索$/ })).toBeDisabled();
  });
  it('retries preparing the same selection using the same idempotency key', async () => {
    vi.mocked(prepareSearchNotes).mockRejectedValueOnce(new Error('创建失败'));
    renderSearch();
    await submit();
    fireEvent.click(screen.getByLabelText('下载搜索笔记：第一条搜索结果'));
    await screen.findByText('创建失败');
    const dialog = document.querySelector('[role="dialog"]') as HTMLElement;
    fireEvent.click(within(dialog).getByText('重试'));
    await screen.findByTestId('search-download-targets');
    expect(vi.mocked(prepareSearchNotes).mock.calls[0][0].request_id).toBe(
      vi.mocked(prepareSearchNotes).mock.calls[1][0].request_id,
    );
  });
  it('keeps only the current page visible and retries a failed next-page request without losing it', async () => {
    vi.mocked(startSearch).mockImplementation(async (input) =>
      page(input.request_id, [card], true),
    );
    vi.mocked(nextSearchPage)
      .mockRejectedValueOnce(new Error('下一页暂时不可用'))
      .mockImplementation(async (input) => page(input.session_id, [second], false, 2));
    renderSearch();
    await submit();
    fireEvent.click(screen.getByLabelText('选择搜索笔记：第一条搜索结果'));
    fireEvent.click(screen.getByLabelText('下一页搜索结果'));
    await screen.findByText('下一页暂时不可用');
    expect(screen.getByText('第 1 页')).toBeInTheDocument();
    expect(screen.getByLabelText('选择搜索笔记：第一条搜索结果')).toBeChecked();
    fireEvent.click(screen.getByText('重试'));
    await screen.findByLabelText('选择搜索笔记：第二条搜索结果');
    expect(screen.getByText('下载所选 1 条')).toBeEnabled();
    fireEvent.click(screen.getByText('下载所选 1 条'));
    await waitFor(() =>
      expect(prepareSearchNotes).toHaveBeenCalledWith(
        expect.objectContaining({ note_ids: [card.id] }),
      ),
    );
  });
  it('selects only the current page and uses the backend session identifier, not the request key', async () => {
    vi.mocked(startSearch).mockResolvedValue(page('search:v1:opaque-session', [card], true));
    vi.mocked(nextSearchPage).mockImplementation(async (input) =>
      page(input.session_id, [second], false, 2),
    );
    renderSearch();
    await submit();
    fireEvent.click(screen.getByLabelText('下一页搜索结果'));
    await screen.findByLabelText('选择搜索笔记：第二条搜索结果');
    expect(nextSearchPage).toHaveBeenCalledWith(
      { session_id: 'search:v1:opaque-session', page: 2 },
      expect.any(AbortSignal),
    );
    fireEvent.click(screen.getByLabelText('全选本页搜索结果'));
    fireEvent.click(screen.getByText('下载所选 1 条'));
    await waitFor(() =>
      expect(prepareSearchNotes).toHaveBeenCalledWith(
        expect.objectContaining({ session_id: 'search:v1:opaque-session', note_ids: [second.id] }),
      ),
    );
  });
  it('restores the current page and selection when returning without another page request', async () => {
    vi.mocked(startSearch).mockImplementation(async (input) =>
      page(input.request_id, [card], true),
    );
    vi.mocked(nextSearchPage).mockImplementation(async (input) =>
      page(input.session_id, [second], false, 2),
    );
    const view = renderSearch();
    await submit();
    fireEvent.click(screen.getByLabelText('下一页搜索结果'));
    fireEvent.click(await screen.findByLabelText('选择搜索笔记：第二条搜索结果'));
    view.unmount();
    renderSearch(view.client);
    expect(await screen.findByLabelText('选择搜索笔记：第二条搜索结果')).toBeChecked();
    expect(screen.getByText('第 2 页')).toBeInTheDocument();
    expect(startSearch).toHaveBeenCalledTimes(1);
    expect(nextSearchPage).toHaveBeenCalledTimes(1);
  });
  it('opens settings for unified diagnostic metrics', async () => {
    renderSearch();
    await submit();
    expect(getSearchCacheStats).not.toHaveBeenCalled();
    fireEvent.click(screen.getByLabelText('查看搜索缓存指标'));
    expect(screen.getByTestId('location')).toHaveTextContent('/settings?section=cache');
    expect(getSearchCacheStats).not.toHaveBeenCalled();
  });
  it('reuses a prepared preview when the session key differs from the search request', async () => {
    vi.mocked(startSearch).mockResolvedValue(page('search:v1:opaque-session', [card]));
    renderSearch();
    await submit();
    fireEvent.click(screen.getByLabelText('预览搜索笔记：第一条搜索结果'));
    await screen.findByTestId('search-note-preview');
    const dialog = document.querySelector('[role="dialog"]') as HTMLElement;
    fireEvent.click(within(dialog).getByLabelText('关闭'));
    fireEvent.click(screen.getByLabelText('下载搜索笔记：第一条搜索结果'));
    await screen.findByTestId('search-download-targets');
    expect(prepareSearchNotes).toHaveBeenCalledTimes(1);
  });
  it('prevents page navigation and selection after the session deadline', async () => {
    vi.mocked(startSearch).mockResolvedValue({
      ...page('expired', [card], true),
      expires_at_ms: Date.now() - 1000,
    });
    renderSearch();
    await submit();
    await screen.findByText('搜索会话已过期，请重新搜索');
    expect(screen.getByLabelText('下一页搜索结果')).toBeDisabled();
    expect(screen.getByLabelText('选择搜索笔记：第一条搜索结果')).toBeDisabled();
    expect(nextSearchPage).not.toHaveBeenCalled();
  });
});

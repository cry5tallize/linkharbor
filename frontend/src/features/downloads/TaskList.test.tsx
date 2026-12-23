import { act, fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { ThemeProvider } from '@/app/theme/ThemeProvider';
import {
  DownloadState,
  DownloadBatchAction,
  ThemeMode,
  Platform,
  type DownloadConfig,
  type DownloadTask,
} from '@/shared/contracts';
import { TaskList } from './TaskList';
import {
  listDownloadTasks,
  getDownloadTask,
  downloadActionTargets,
  resumeDownload,
  openDownloadDirectory,
  applyDownloadCommand,
} from './api';
import { CreateDownloadDrawer } from './CreateDrawer';
import { progressStore } from './progress-store';
import { resetTaskViews } from './task-view-state';
import { executeTargets } from './quick-actions';

vi.mock('./api', () => ({
  listDownloadTasks: vi.fn(),
  getDownloadTask: vi.fn(),
  downloadActionTargets: vi.fn(),
  pauseDownload: vi.fn(),
  resumeDownload: vi.fn(),
  cancelDownload: vi.fn(),
  retryDownload: vi.fn(),
  openDownloadDirectory: vi.fn(),
  applyDownloadCommand: vi.fn(),
}));
vi.mock('./TaskDrawer', () => ({ TaskDrawer: () => null }));
vi.mock('./CreateDrawer', () => ({ CreateDownloadDrawer: vi.fn(() => null) }));

const task = (id: string, state: DownloadState): DownloadTask => ({
  id,
  state,
  title: id,
  batch_id: '',
  live_pairs: null,
  platform: Platform.XHS,
  note_id: `note-${id}`,
  snapshot_id: `snapshot-${id}`,
  author_id: 'author',
  author_name: '作者',
  account_id: 'account',
  relative_directory: id,
  plan_hash: '',
  config: { output: { directory: 'D:/Downloads' } } as DownloadConfig,
  planned_items: 2,
  successful_items: 1,
  skipped_items: 0,
  failed_items: 0,
  fulfilled_items: 1,
  completed_bytes: 1024,
  transferred_bytes: 1024,
  current_item_id: '',
  current_sequence: 1,
  current_bytes: 0,
  current_total: null,
  failure: null,
  created_at_ms: Date.now(),
  started_at_ms: Date.now(),
  finished_at_ms: null,
  updated_at_ms: Date.now(),
  revision: 1,
  history_at_ms: 0,
});
const page = (items: DownloadTask[], has_more = false, total = items.length) => ({
  items,
  has_more,
  next_at_ms: 1234,
  next_id: 'cursor',
  total,
  facets: {
    all: items.length,
    pending: items.length,
    active: 0,
    paused: 0,
    attention: 0,
    transferring: 0,
    waiting: 0,
    ended: 0,
    ongoing: 0,
    finished: 0,
  },
});
const pageButton = (number: number) =>
  within(screen.getByLabelText('下载任务分页')).getByRole('button', {
    name: '第 ' + number + ' 页',
  });
it('confirms batch record deletion and only removes files when checked', async () => {
  vi.mocked(listDownloadTasks).mockResolvedValue(
    page([task('done-a', DownloadState.Succeeded), task('done-b', DownloadState.Failed)]),
  );
  vi.mocked(applyDownloadCommand).mockResolvedValue({
    items: [
      { id: 'done-a', state: DownloadState.Succeeded, error: '' },
      { id: 'done-b', state: DownloadState.Failed, error: '' },
    ],
  });
  renderTasks();
  const record = await screen.findByLabelText('下载任务：done-a');
  expect(within(record).getByRole('button', { name: 'done-a' })).toBeInTheDocument();
  fireEvent.click(screen.getByLabelText('批量操作下载任务'));
  fireEvent.click(screen.getByLabelText('选择本页任务'));
  fireEvent.click(screen.getByRole('button', { name: /删除 2 条记录/ }));
  const dialog = await screen.findByRole('dialog');
  const checkbox = within(dialog).getByLabelText('同时删除已下载文件');
  expect(checkbox).not.toBeChecked();
  expect(applyDownloadCommand).not.toHaveBeenCalled();
  fireEvent.click(checkbox);
  fireEvent.click(within(dialog).getByRole('button', { name: '删除记录和文件' }));
  await waitFor(() =>
    expect(applyDownloadCommand).toHaveBeenCalledWith(
      expect.objectContaining({
        action: DownloadBatchAction.ActionDelete,
        task_ids: ['done-a', 'done-b'],
        delete_files: true,
      }),
    ),
  );
});
function renderTasks(
  path = '/downloads',
  client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  }),
) {
  return render(
    <QueryClientProvider client={client}>
      <ThemeProvider mode={ThemeMode.ThemeLight}>
        <MemoryRouter initialEntries={[path]}>
          <TaskList />
        </MemoryRouter>
      </ThemeProvider>
    </QueryClientProvider>,
  );
}

beforeEach(() => {
  resetTaskViews();
  progressStore.reset();
  progressStore.merge([], true);
  vi.mocked(listDownloadTasks).mockReset();
  vi.mocked(downloadActionTargets).mockReset();
  vi.mocked(applyDownloadCommand).mockReset();
  vi.mocked(listDownloadTasks).mockResolvedValue(page([]));
});

describe('task list commands and filters', () => {
  it('shows queue position, claim waits and saved media instead of inactive progress bars', async () => {
    vi.mocked(listDownloadTasks).mockResolvedValue(
      page([
        { ...task('队首', DownloadState.Queued), queue_position: 1 },
        { ...task('等待中', DownloadState.Queued), queue_position: 23 },
        { ...task('重复笔记', DownloadState.Queued), queue_position: -1 },
        {
          ...task('旅行记录', DownloadState.Succeeded),
          preview: {
            images: 7,
            videos: 1,
            texts: 0,
            extras: 0,
            motions: 0,
            files: [],
            reused: 0,
            cover_url: '',
            active_millis: null,
          },
        },
      ]),
    );
    renderTasks();
    expect(await screen.findByText('前方还有 22 个任务')).toBeInTheDocument();
    expect(screen.getByText('已到队首，等待空闲下载位')).toBeInTheDocument();
    expect(screen.getByText('等待同一笔记的任务结束')).toBeInTheDocument();
    expect(screen.getByText('7 张图片 · 1 个视频')).toBeInTheDocument();
    expect(screen.queryByRole('progressbar')).not.toBeInTheDocument();
  });
  it('filters from metrics and clears only ended records across pages after confirmation', async () => {
    const first = page([task('first', DownloadState.Succeeded)], true, 2);
    first.facets.ended = 2;
    vi.mocked(listDownloadTasks).mockResolvedValue(first);
    vi.mocked(downloadActionTargets).mockResolvedValue(['first', 'last']);
    vi.mocked(applyDownloadCommand).mockResolvedValue({ items: [] });
    renderTasks('/downloads?group=ended&q=旅行');
    fireEvent.click(await screen.findByText('清除已结束记录'));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText(/搜索“旅行”/)).toBeInTheDocument();
    const confirm = await within(dialog).findByText('清除 2 条');
    expect(listDownloadTasks).toHaveBeenCalledTimes(1);
    expect(downloadActionTargets).toHaveBeenCalledTimes(1);
    expect(downloadActionTargets).toHaveBeenCalledWith(
      expect.objectContaining({ group: 9, search: '旅行' }),
      DownloadBatchAction.ActionDelete,
      expect.any(AbortSignal),
    );
    expect(applyDownloadCommand).not.toHaveBeenCalled();
    fireEvent.click(confirm);
    await waitFor(() =>
      expect(applyDownloadCommand).toHaveBeenCalledWith(
        expect.objectContaining({
          action: DownloadBatchAction.ActionDelete,
          task_ids: ['first', 'last'],
          delete_files: false,
        }),
      ),
    );
    await within(dialog).findByText(/部分任务未返回结果/);
    fireEvent.click(within(dialog).getByLabelText('关闭', { selector: 'button' }));
    const metrics = await screen.findByLabelText('下载实时指标');
    fireEvent.click(within(metrics).getByLabelText('展开下载指标'));
    fireEvent.click(within(metrics).getByText('异常'));
    await waitFor(() =>
      expect(listDownloadTasks).toHaveBeenLastCalledWith(
        expect.objectContaining({ group: 4, search: '旅行' }),
        expect.any(AbortSignal),
      ),
    );
  });
  it('splits 201 tasks into independent requests and reports partial success', async () => {
    const ids = Array.from({ length: 201 }, (_, i) => String(i));
    vi.mocked(applyDownloadCommand).mockImplementation(async ({ task_ids }) => ({
      items: (task_ids ?? []).map((id) => ({
        id,
        state: DownloadState.Paused,
        error: id === '200' ? '状态已变化' : '',
      })),
    }));
    const done = vi.fn();
    await expect(executeTargets(DownloadBatchAction.ActionPause, ids, done)).rejects.toThrow(
      '已完成 200/201 条：状态已变化',
    );
    const calls = vi.mocked(applyDownloadCommand).mock.calls;
    expect(calls.map(([command]) => command.task_ids?.length)).toEqual([200, 1]);
    expect(calls[0][0].request_id).not.toEqual(calls[1][0].request_id);
    expect(done).toHaveBeenCalledWith(ids.slice(0, 200));
  });
  it('retries failures without resuming interrupted tasks in the same search', async () => {
    const result = page([
      task('failed', DownloadState.Failed),
      task('interrupted', DownloadState.Interrupted),
    ]);
    result.facets.attention = 2;
    result.facets.ongoing = 1;
    vi.mocked(downloadActionTargets).mockResolvedValue(['failed']);
    vi.mocked(listDownloadTasks).mockResolvedValue(result);
    vi.mocked(applyDownloadCommand).mockResolvedValue({
      items: [{ id: 'failed', state: DownloadState.Queued, error: '' }],
    });
    renderTasks('/downloads?group=attention&q=旅行');
    fireEvent.click(await screen.findByText('重试失败任务'));
    const dialog = await screen.findByRole('dialog');
    fireEvent.click(await within(dialog).findByText('重试 1 条'));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(applyDownloadCommand).toHaveBeenCalledWith(
      expect.objectContaining({ action: DownloadBatchAction.ActionRetry, task_ids: ['failed'] }),
    );
  });
  it('restores the chosen sort after leaving the page', async () => {
    const view = renderTasks();
    fireEvent.mouseDown(screen.getByLabelText('任务排序'));
    fireEvent.click(
      await screen.findByText('最早添加', { selector: '.ant-select-item-option-content' }),
    );
    await waitFor(() =>
      expect(listDownloadTasks).toHaveBeenLastCalledWith(
        expect.objectContaining({ sort: 'oldest' }),
        expect.any(AbortSignal),
      ),
    );
    view.unmount();
    vi.mocked(listDownloadTasks).mockClear();
    renderTasks();
    await waitFor(() =>
      expect(listDownloadTasks).toHaveBeenCalledWith(
        expect.objectContaining({ sort: 'oldest' }),
        expect.any(AbortSignal),
      ),
    );
  });
  it('switches List and Grid without refetching or losing selection, and remembers the view', async () => {
    vi.mocked(listDownloadTasks).mockResolvedValue({
      ...page([task('旅行任务', DownloadState.Running)]),
      facets: {
        all: 20,
        pending: 10,
        active: 5,
        paused: 3,
        attention: 2,
        transferring: 0,
        waiting: 0,
        ended: 0,
        ongoing: 8,
        finished: 12,
      },
    });
    const view = renderTasks('/downloads?q=旅行&state=3');
    await screen.findByLabelText('下载任务：旅行任务');
    expect(
      view.container.querySelector('.task-content-toolbar .download-metrics-float'),
    ).not.toBeInTheDocument();
    expect(screen.getByLabelText('下载实时指标')).toHaveClass('download-metrics-float');
    expect(screen.queryByRole('group', { name: '任务范围' })).not.toBeInTheDocument();
    expect(screen.getByRole('radio', { name: '列表视图' })).toBeChecked();
    expect(screen.queryByText('List')).not.toBeInTheDocument();
    expect(screen.queryByText('Grid')).not.toBeInTheDocument();
    fireEvent.click(screen.getByLabelText('批量操作下载任务'));
    fireEvent.click(screen.getByLabelText('选择下载任务：旅行任务'));
    const requests = vi.mocked(listDownloadTasks).mock.calls.length;
    fireEvent.click(screen.getByRole('radio', { name: '网格视图' }));
    expect(view.container.querySelector('.download-task-grid')).toBeInTheDocument();
    expect(screen.getByLabelText('选择下载任务：旅行任务')).toBeChecked();
    expect(screen.getByLabelText('搜索下载记录')).toHaveValue('旅行');
    await waitFor(() => expect(listDownloadTasks).toHaveBeenCalledTimes(requests));
    view.unmount();
    const restored = renderTasks();
    expect(screen.getByRole('radio', { name: '网格视图' })).toBeChecked();
    await screen.findByLabelText('下载任务：旅行任务');
    fireEvent.click(screen.getByRole('radio', { name: '列表视图' }));
    expect(restored.container.querySelector('.download-task-list')).toBeInTheDocument();
    expect(screen.getByLabelText('选择下载任务：旅行任务')).toBeChecked();
  }, 10000);
  it('selects loaded tasks and retains failed batch items for recovery', async () => {
    vi.mocked(listDownloadTasks).mockResolvedValue(
      page([task('第一条', DownloadState.Running), task('第二条', DownloadState.Running)]),
    );
    vi.mocked(applyDownloadCommand).mockResolvedValue({
      items: [
        { id: '第一条', state: DownloadState.Paused, error: '' },
        { id: '第二条', state: DownloadState.Running, error: '暂时无法暂停' },
      ],
    });
    renderTasks();
    await screen.findByLabelText('下载任务：第一条');
    fireEvent.click(screen.getByLabelText('批量操作下载任务'));
    fireEvent.click(screen.getByLabelText('选择本页任务'));
    fireEvent.click(screen.getByRole('button', { name: /暂停 2 条/ }));
    await screen.findByText('部分任务操作未完成，已保留选择');
    expect(screen.getByLabelText('选择下载任务：第一条')).not.toBeChecked();
    expect(screen.getByLabelText('选择下载任务：第二条')).toBeChecked();
    expect(screen.getByText('第二条：暂时无法暂停')).toBeInTheDocument();
  });
  it('shows completed records by default without adding a status scope bar', async () => {
    vi.mocked(listDownloadTasks).mockResolvedValue(
      page([task('已保存的笔记', DownloadState.Succeeded)]),
    );
    renderTasks();
    await screen.findByRole('button', { name: '已保存的笔记' });
    expect(screen.queryByRole('group', { name: '任务范围' })).not.toBeInTheDocument();
    expect(listDownloadTasks).toHaveBeenCalledWith(
      expect.objectContaining({ group: 0 }),
      expect.any(AbortSignal),
    );
  });
  it('defaults to all tasks and submits an explicit selection for batch pause', async () => {
    vi.mocked(listDownloadTasks).mockResolvedValue(page([task('下载中', DownloadState.Running)]));
    vi.mocked(applyDownloadCommand).mockResolvedValue({
      items: [{ id: '下载中', state: DownloadState.Paused, error: '' }],
    });
    renderTasks();
    await screen.findByRole('button', { name: '下载中' });
    expect(listDownloadTasks).toHaveBeenCalledWith(
      expect.objectContaining({ group: 0 }),
      expect.any(AbortSignal),
    );
    fireEvent.click(screen.getByLabelText('批量操作下载任务'));
    fireEvent.click(screen.getByLabelText('选择下载任务：下载中'));
    fireEvent.click(screen.getByRole('button', { name: /暂停 1 条/ }));
    await waitFor(() =>
      expect(applyDownloadCommand).toHaveBeenCalledWith(
        expect.objectContaining({ action: 1, task_ids: ['下载中'] }),
      ),
    );
    await waitFor(() => expect(screen.getByLabelText('选择下载任务：下载中')).not.toBeChecked());
  });
  it('keeps server filters when loading the next page', async () => {
    vi.mocked(listDownloadTasks)
      .mockResolvedValueOnce(page([task('第一条', DownloadState.Paused)], true, 40))
      .mockResolvedValue(page([task('第二条', DownloadState.Paused)], false, 40));
    renderTasks(`/downloads?state=${DownloadState.Paused}&note=note-id`);
    await screen.findByLabelText('下载任务分页');
    fireEvent.click(pageButton(2));
    await waitFor(() =>
      expect(listDownloadTasks).toHaveBeenLastCalledWith(
        {
          limit: 20,
          page: 2,
          sort: 'smart',
          before_at_ms: 0,
          before_id: '',
          state: DownloadState.Paused,
          note_id: 'note-id',
          author_id: '',
          search: '',
          since_ms: 0,
          batch_id: '',
          group: 0,
          until_ms: 0,
        },
        expect.any(AbortSignal),
      ),
    );
    expect(await screen.findByRole('button', { name: '第二条' })).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: '第一条' })).not.toBeInTheDocument();
  });
  it('jumps directly to a page and switches cached pages with cross-page selection', async () => {
    vi.mocked(listDownloadTasks).mockImplementation(async (input) =>
      page([task('第' + input.page + '页任务', DownloadState.Paused)], false, 61),
    );
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const view = renderTasks('/downloads', client);
    await screen.findByText('第1页任务', { selector: '.download-card-title' });
    expect(view.container.querySelector('.library-result-count')).not.toBeInTheDocument();
    expect(screen.queryByText('加载更多记录')).not.toBeInTheDocument();
    fireEvent.click(screen.getByLabelText('批量操作下载任务'));
    fireEvent.click(screen.getByLabelText('选择本页任务'));
    fireEvent.click(pageButton(3));
    await screen.findByText('第3页任务', { selector: '.download-card-title' });
    expect(listDownloadTasks).toHaveBeenCalledTimes(2);
    expect(vi.mocked(listDownloadTasks).mock.calls.map(([input]) => input.page)).toEqual([1, 3]);
    expect(screen.getByText('1 条不在当前列表')).toBeInTheDocument();
    fireEvent.click(screen.getByLabelText('选择本页任务'));
    fireEvent.click(pageButton(1));
    await screen.findByText('第1页任务', { selector: '.download-card-title' });
    expect(listDownloadTasks).toHaveBeenCalledTimes(2);
    expect(screen.getByLabelText('选择下载任务：第1页任务')).toBeChecked();
  }, 10000);
  it('restores the page when returning to the workspace', async () => {
    vi.mocked(listDownloadTasks).mockImplementation(async (input) =>
      page([task('第' + input.page + '页任务', DownloadState.Paused)], false, 61),
    );
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    const view = renderTasks('/downloads', client);
    await screen.findByLabelText('下载任务分页');
    fireEvent.click(pageButton(3));
    await screen.findByText('第3页任务', { selector: '.download-card-title' });
    view.unmount();
    renderTasks('/downloads', client);
    await screen.findByText('第3页任务', { selector: '.download-card-title' });
    expect(pageButton(3)).toHaveAttribute('aria-current', 'page');
    expect(listDownloadTasks).toHaveBeenCalledTimes(2);
  });
  it('keeps the current page on failure and retries the requested page', async () => {
    vi.mocked(listDownloadTasks)
      .mockResolvedValueOnce(page([task('当前任务', DownloadState.Paused)], true, 40))
      .mockRejectedValueOnce(new Error('分页读取失败'))
      .mockResolvedValue(page([task('下一页任务', DownloadState.Paused)], false, 40));
    renderTasks();
    await screen.findByText('当前任务', { selector: '.download-card-title' });
    fireEvent.click(pageButton(2));
    await screen.findByText('翻页失败，保留当前页');
    expect(screen.getByText('当前任务', { selector: '.download-card-title' })).toBeInTheDocument();
    expect(pageButton(1)).toHaveAttribute('aria-current', 'page');
    fireEvent.click(screen.getByText('重试翻页'));
    await screen.findByText('下一页任务', { selector: '.download-card-title' });
    expect(pageButton(2)).toHaveAttribute('aria-current', 'page');
  });
  it('returns to a valid page when a refresh shrinks the result count', async () => {
    let shrunk = false;
    vi.mocked(listDownloadTasks).mockImplementation(async (input) =>
      page(
        input.page === 2 && shrunk
          ? []
          : [task('第' + input.page + '页任务', DownloadState.Paused)],
        false,
        shrunk ? 1 : 40,
      ),
    );
    renderTasks();
    await screen.findByText('第1页任务', { selector: '.download-card-title' });
    fireEvent.click(pageButton(2));
    await screen.findByText('第2页任务', { selector: '.download-card-title' });
    shrunk = true;
    fireEvent.click(screen.getByLabelText('刷新下载记录'));
    await screen.findByText('第1页任务', { selector: '.download-card-title' });
    expect(pageButton(1)).toHaveAttribute('aria-current', 'page');
    await waitFor(() =>
      expect(
        within(screen.getByLabelText('下载任务分页')).queryByRole('button', { name: '第 2 页' }),
      ).not.toBeInTheDocument(),
    );
  });
  it('changes page size and starts at the first page while preserving filters', async () => {
    vi.mocked(listDownloadTasks).mockImplementation(async (input) =>
      page([task(input.limit + '条页任务', DownloadState.Paused)], false, 61),
    );
    renderTasks('/downloads?group=ongoing&q=旅行');
    await screen.findByLabelText('下载任务分页');
    const content = screen.getByLabelText('下载任务内容');
    const footer = screen.getByLabelText('下载任务分页');
    const statusBar = footer.closest('.download-status-bar');
    expect(content.parentElement).toBe(statusBar?.parentElement);
    expect(statusBar).toContainElement(screen.getByLabelText('展开下载指标'));
    expect(content.contains(footer)).toBe(false);
    fireEvent.mouseDown(screen.getByRole('combobox', { name: '每页任务数' }));
    fireEvent.click(await screen.findByText('50 条/页'));
    await screen.findByText('50条页任务', { selector: '.download-card-title' });
    expect(content.querySelector('.download-task-list')).toBeInTheDocument();
    expect(listDownloadTasks).toHaveBeenLastCalledWith(
      expect.objectContaining({ limit: 50, page: 1, group: 5, search: '旅行' }),
      expect.any(AbortSignal),
    );
    expect(pageButton(1)).toHaveAttribute('aria-current', 'page');
  });
  it('does not let a pending page request overwrite a newly selected tab', async () => {
    let complete!: (result: ReturnType<typeof page>) => void;
    vi.mocked(listDownloadTasks).mockImplementation(async (input) => {
      if (input.group === 9) return page([task('已结束任务', DownloadState.Succeeded)]);
      if (input.page === 2)
        return new Promise((resolve) => {
          complete = resolve;
        });
      return page([task('第一页任务', DownloadState.Paused)], true, 40);
    });
    renderTasks();
    await screen.findByLabelText('下载任务分页');
    fireEvent.click(pageButton(2));
    fireEvent.click(within(screen.getByRole('tablist')).getByRole('tab', { name: /已结束/ }));
    await screen.findByText('已结束任务', { selector: '.download-card-title' });
    await act(async () => {
      complete(page([task('旧请求任务', DownloadState.Paused)], false, 40));
    });
    expect(
      screen.getByText('已结束任务', { selector: '.download-card-title' }),
    ).toBeInTheDocument();
    expect(
      screen.queryByText('旧请求任务', { selector: '.download-card-title' }),
    ).not.toBeInTheDocument();
    expect(pageButton(1)).toHaveAttribute('aria-current', 'page');
  });

  it('resumes the selected task through the existing backend command', async () => {
    vi.mocked(listDownloadTasks).mockResolvedValue(page([task('暂停任务', DownloadState.Paused)]));
    vi.mocked(resumeDownload).mockResolvedValue(task('暂停任务', DownloadState.Queued));
    renderTasks();
    fireEvent.click(await screen.findByRole('button', { name: /恢复/ }));
    await waitFor(() => expect(resumeDownload).toHaveBeenCalledWith('暂停任务'));
  });

  it('removes a task from the running filter when a live event pauses it', async () => {
    const running = task('实时任务', DownloadState.Running);
    vi.mocked(listDownloadTasks).mockResolvedValue(page([running]));
    renderTasks(`/downloads?state=${DownloadState.Running}`);
    await screen.findByRole('button', { name: '实时任务' });
    act(() =>
      progressStore.merge([{ ...running, state: DownloadState.Paused, revision: 2 }], true),
    );
    expect(screen.queryByRole('button', { name: '实时任务' })).not.toBeInTheDocument();
    expect(screen.getByText('没有找到匹配的记录')).toBeInTheDocument();
  });
  it('immediately updates group membership when an active task is paused', async () => {
    const running = task('状态分组任务', DownloadState.Running);
    vi.mocked(listDownloadTasks).mockResolvedValue(page([running]));
    renderTasks('/downloads?group=active');
    await screen.findByRole('button', { name: '状态分组任务' });
    act(() =>
      progressStore.merge([{ ...running, state: DownloadState.Paused, revision: 2 }], true),
    );
    expect(screen.queryByRole('button', { name: '状态分组任务' })).not.toBeInTheDocument();
    expect(screen.getByText('没有找到匹配的记录')).toBeInTheDocument();
    fireEvent.click(screen.getByRole('button', { name: /清除筛选/ }));
    expect(await screen.findByRole('button', { name: '状态分组任务' })).toBeInTheDocument();
    await waitFor(() =>
      expect(listDownloadTasks).toHaveBeenLastCalledWith(
        expect.objectContaining({ group: 0 }),
        expect.any(AbortSignal),
      ),
    );
  });

  it('shows successful and failed results in the finished tab and preserves result actions', async () => {
    const today = task('今天完成', DownloadState.Succeeded);
    const original = {
      ...today.config,
      output: { ...today.config.output, directory: 'D:/Original' },
    };
    vi.mocked(getDownloadTask)
      .mockReset()
      .mockResolvedValue({ ...today, config: original });
    const yesterday = task('昨天失败', DownloadState.Failed);
    yesterday.finished_at_ms = new Date().setHours(-12, 0, 0, 0);
    today.finished_at_ms = Date.now();
    vi.mocked(listDownloadTasks).mockResolvedValue(
      page([today, yesterday, task('仍在暂停', DownloadState.Paused)]),
    );
    renderTasks('/downloads?group=finished');
    await screen.findByText('今天完成', { selector: '.download-card-title' });
    expect(listDownloadTasks).toHaveBeenCalledWith(
      expect.objectContaining({ group: 6 }),
      expect.any(AbortSignal),
    );
    expect(screen.getByText('昨天失败', { selector: '.download-card-title' })).toBeInTheDocument();
    expect(
      screen.queryByText('仍在暂停', { selector: '.download-card-title' }),
    ).not.toBeInTheDocument();
    expect(within(screen.getByRole('tablist')).getByRole('tab', { name: /全部/ })).toHaveAttribute(
      'aria-selected',
      'true',
    );
    fireEvent.click(screen.getByLabelText('打开笔记目录：今天完成'));
    await waitFor(() =>
      expect(vi.mocked(openDownloadDirectory).mock.calls[0]?.[0]).toBe('今天完成'),
    );
    fireEvent.click(screen.getByLabelText('更多操作：今天完成'));
    expect(getDownloadTask).not.toHaveBeenCalled();
    fireEvent.click(await screen.findByText('重新下载'));
    await waitFor(() =>
      expect(getDownloadTask).toHaveBeenCalledWith(today.id, expect.any(AbortSignal)),
    );
    await waitFor(() =>
      expect(vi.mocked(CreateDownloadDrawer).mock.lastCall?.[0]).toMatchObject({
        open: true,
        snapshotID: today.snapshot_id,
        initialConfig: original,
        force: true,
      }),
    );
  });

  it('shows native directory errors when opening a finished record fails', async () => {
    vi.mocked(listDownloadTasks).mockResolvedValue(
      page([task('完成的笔记', DownloadState.Succeeded)]),
    );
    vi.mocked(openDownloadDirectory).mockRejectedValueOnce(
      new Error('无法打开下载目录：路径不存在'),
    );
    renderTasks('/downloads?group=finished');
    fireEvent.click(await screen.findByRole('button', { name: '打开笔记目录：完成的笔记' }));
    expect(await screen.findByText('无法打开下载目录：路径不存在')).toBeInTheDocument();
  });
  it('switches among six status tabs using server groups and retains search', async () => {
    vi.mocked(listDownloadTasks).mockResolvedValue(
      page([task('可恢复中断', DownloadState.Interrupted)]),
    );
    renderTasks('/downloads?q=旅行');
    await screen.findByText('可恢复中断', { selector: '.download-card-title' });
    const tabs = within(screen.getByRole('tablist'));
    expect(tabs.getAllByRole('tab')).toHaveLength(6);
    fireEvent.click(tabs.getByRole('tab', { name: /异常/ }));
    await waitFor(() =>
      expect(listDownloadTasks).toHaveBeenLastCalledWith(
        expect.objectContaining({ sort: 'smart', group: 4, search: '旅行' }),
        expect.any(AbortSignal),
      ),
    );
    expect(
      screen.getByText('可恢复中断', { selector: '.download-card-title' }),
    ).toBeInTheDocument();
    fireEvent.click(tabs.getByRole('tab', { name: /已结束/ }));
    await waitFor(() =>
      expect(listDownloadTasks).toHaveBeenLastCalledWith(
        expect.objectContaining({ group: 9, search: '旅行' }),
        expect.any(AbortSignal),
      ),
    );
    await waitFor(() =>
      expect(
        screen.queryByText('可恢复中断', { selector: '.download-card-title' }),
      ).not.toBeInTheDocument(),
    );
    fireEvent.click(tabs.getByRole('tab', { name: /全部/ }));
    expect(tabs.getByRole('tab', { name: /全部/ })).toHaveAttribute('aria-selected', 'true');
    expect(
      screen.getByText('可恢复中断', { selector: '.download-card-title' }),
    ).toBeInTheDocument();
    expect(listDownloadTasks).toHaveBeenCalledTimes(3);
  });
  it('moves a retried finished task out of the finished tab on a live state change', async () => {
    const failed = task('失败任务', DownloadState.Failed);
    vi.mocked(listDownloadTasks).mockResolvedValue(page([failed]));
    renderTasks('/downloads?group=finished');
    await screen.findByLabelText('下载任务：失败任务');
    act(() => progressStore.merge([{ ...failed, state: DownloadState.Queued, revision: 2 }], true));
    expect(screen.queryByRole('button', { name: '失败任务' })).not.toBeInTheDocument();
    expect(screen.getByText('暂无已结束的任务')).toBeInTheDocument();
  });
});

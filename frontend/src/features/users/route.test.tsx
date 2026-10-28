import { render, screen, fireEvent, waitFor, within } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MemoryRouter } from 'react-router';
import { beforeEach, describe, it, expect, vi } from 'vitest';
import { ThemeProvider } from '@/app/theme/ThemeProvider';
import {
  ThemeMode,
  Platform,
  UserListKind,
  type UserPage,
  type SearchCard,
} from '@/shared/contracts';
import { fixtureAccount, fixtureJob, fixtureItem, fixtureUserID } from '@/test/fixtures';
import { listAccounts } from '@/features/accounts/api';
import { getCollection, getCollectionItems } from '@/features/parsing/api';
import { getUserProfile, startUserList, nextUserPage, prepareUserNotes } from './api';
import { Component } from './route';
import { resetUserContexts } from './state';

vi.mock('./api', () => ({
  getUserProfile: vi.fn(),
  startUserList: vi.fn(),
  nextUserPage: vi.fn(),
  prepareUserNotes: vi.fn(),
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
    <div data-testid="user-preview">{snapshotID}</div>
  ),
}));
vi.mock('@/features/downloads/DownloadPanel', () => ({
  DownloadPanel: ({ snapshotIDs }: { snapshotIDs: string[] }) => (
    <div data-testid="user-download">{snapshotIDs.join(',')}</div>
  ),
}));

const card: SearchCard = {
  id: 'aaaaaaaaaaaaaaaaaaaaaaaa',
  title: '发布第一条',
  kind: 'normal',
  cover_url: 'https://cdn.test/cover.jpg',
  author_id: fixtureUserID,
  author_name: '作者',
  author_avatar: '',
  likes: '3',
};
const second = { ...card, id: 'cccccccccccccccccccccccc', title: '发布第二条' };
const collected = { ...card, id: 'dddddddddddddddddddddddd', title: '收藏第一条' };
function page(items: SearchCard[], kind = UserListKind.Posted, number = 1, more = false): UserPage {
  return {
    session_id: 'opaque:' + (kind === UserListKind.Posted ? 'posted' : 'collected'),
    user_id: fixtureUserID,
    platform: Platform.XHS,
    kind,
    page: number,
    items,
    has_more: more,
    total: null,
    warnings: [],
    limit_reason: '',
    cache_hit: false,
    fetched_at_ms: Date.now(),
    expires_at_ms: Date.now() + 1800000,
    loaded_pages: number,
  };
}
function renderUsers(
  client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  }),
  route = '/users',
) {
  const view = render(
    <QueryClientProvider client={client}>
      <ThemeProvider mode={ThemeMode.ThemeLight}>
        <MemoryRouter initialEntries={[route]}>
          <Component />
        </MemoryRouter>
      </ThemeProvider>
    </QueryClientProvider>,
  );
  return { ...view, client };
}
async function openUser() {
  await screen.findByText('登录用户');
  const field = screen.getByLabelText('用户主页链接或用户ID');
  fireEvent.change(field, { target: { value: fixtureUserID } });
  fireEvent.submit(field.closest('form')!);
  await screen.findByLabelText('选择用户笔记：发布第一条');
}
beforeEach(() => {
  resetUserContexts();
  vi.mocked(listAccounts).mockResolvedValue([fixtureAccount]);
  vi.mocked(getUserProfile).mockResolvedValue({
    user: { id: fixtureUserID, nickname: '目标用户', avatar_url: '', description: '简介' },
    platform: Platform.XHS,
    cache_hit: false,
    fetched_at_ms: Date.now(),
    expires_at_ms: Date.now() + 1800000,
  });
  vi.mocked(startUserList).mockImplementation(async (input) =>
    page(
      [input.kind === UserListKind.Collected ? collected : card],
      input.kind,
      1,
      input.kind === UserListKind.Posted,
    ),
  );
  vi.mocked(nextUserPage).mockResolvedValue(page([second], UserListKind.Posted, 2));
  vi.mocked(prepareUserNotes).mockResolvedValue(fixtureJob);
  vi.mocked(getCollection).mockResolvedValue(fixtureJob);
  vi.mocked(getCollectionItems).mockResolvedValue({
    items: [fixtureItem],
    has_more: false,
    next_ordinal: 0,
  });
});
describe('user space', () => {
  it('hides the collected tab for a Kuaishou author', async () => {
    vi.mocked(listAccounts).mockResolvedValue([
      { ...fixtureAccount, id: 'ks', platform: Platform.Kuaishou, nickname: '快手账号' },
    ]);
    renderUsers();
    await screen.findByText('快手账号');
    const field = screen.getByLabelText('用户主页链接或用户ID');
    fireEvent.change(field, {
      target: { value: 'https://www.kuaishou.com/profile/3xgqbnzwbmekmqm' },
    });
    fireEvent.submit(field.closest('form')!);
    await screen.findByText('作品');
    expect(screen.queryByText('收藏笔记')).toBeNull();
    expect(vi.mocked(startUserList).mock.lastCall?.[0].user_url).toContain('kuaishou.com');
  });
  it('refreshes the displayed user rather than an unsubmitted draft', async () => {
    renderUsers();
    await openUser();
    fireEvent.change(screen.getByLabelText('用户主页链接或用户ID'), {
      target: { value: 'cccccccccccccccccccccccc' },
    });
    fireEvent.click(screen.getByLabelText('刷新用户空间'));
    await waitFor(() => expect(startUserList).toHaveBeenCalledTimes(2));
    expect(vi.mocked(startUserList).mock.lastCall?.[0].user_url).toBe(fixtureUserID);
    expect(screen.getByLabelText('用户主页链接或用户ID')).toHaveValue('cccccccccccccccccccccccc');
  });
  it('offers a fresh session when the backend has evicted an apparently cached list', async () => {
    vi.mocked(prepareUserNotes).mockRejectedValueOnce(
      new Error('用户列表会话已过期，请刷新用户空间'),
    );
    renderUsers();
    await openUser();
    fireEvent.click(screen.getByLabelText('下载用户笔记：发布第一条'));
    await screen.findByText('刷新用户空间');
    expect(screen.getByLabelText('选择用户笔记：发布第一条')).toBeDisabled();
  });
  it('cancels an initial list request and lets the user reload it', async () => {
    vi.mocked(startUserList).mockImplementationOnce(
      (_, signal) =>
        new Promise((_, reject) => {
          signal?.addEventListener(
            'abort',
            () => reject(new DOMException('cancelled', 'AbortError')),
            { once: true },
          );
        }),
    );
    renderUsers();
    await screen.findByText('登录用户');
    const field = screen.getByLabelText('用户主页链接或用户ID');
    fireEvent.change(field, { target: { value: fixtureUserID } });
    fireEvent.submit(field.closest('form')!);
    await waitFor(() => expect(startUserList).toHaveBeenCalledTimes(1));
    fireEvent.click(screen.getByLabelText('取消用户列表请求'));
    await screen.findByText('列表请求已取消');
    fireEvent.click(screen.getByText('重新加载列表'));
    await screen.findByLabelText('选择用户笔记：发布第一条');
  });
  it('disables cached results when account credentials change', async () => {
    const view = renderUsers();
    await openUser();
    view.client.setQueryData(['accounts'], [{ ...fixtureAccount, credential_version: 2 }]);
    await screen.findByText('访问账号已改变，请刷新用户空间');
    expect(screen.getByLabelText('选择用户笔记：发布第一条')).toBeDisabled();
    expect(screen.getByLabelText('下一页用户笔记')).toBeDisabled();
  });
  it('opens explicitly and keeps published and collected page/selection state separate', async () => {
    renderUsers();
    await screen.findByText('登录用户');
    expect(startUserList).not.toHaveBeenCalled();
    await openUser();
    expect(screen.queryByText(/平台总数/)).not.toBeInTheDocument();
    fireEvent.click(screen.getByLabelText('选择用户笔记：发布第一条'));
    fireEvent.click(screen.getByLabelText('下一页用户笔记'));
    await screen.findByLabelText('选择用户笔记：发布第二条');
    fireEvent.click(screen.getByLabelText('选择用户笔记：发布第二条'));
    fireEvent.click(screen.getByRole('tab', { name: '收藏笔记' }));
    await screen.findByLabelText('选择用户笔记：收藏第一条');
    expect(screen.getByText('第 1 页')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: '下载所选 0 条' })).toBeDisabled();
    fireEvent.click(screen.getByRole('tab', { name: '发布笔记' }));
    expect(await screen.findByLabelText('选择用户笔记：发布第二条')).toBeChecked();
    expect(screen.getByText('第 2 页')).toBeInTheDocument();
    fireEvent.click(screen.getByLabelText('上一页用户笔记'));
    expect(await screen.findByLabelText('选择用户笔记：发布第一条')).toBeChecked();
    fireEvent.click(screen.getByLabelText('下一页用户笔记'));
    expect(await screen.findByLabelText('选择用户笔记：发布第二条')).toBeChecked();
    expect(nextUserPage).toHaveBeenCalledTimes(1);
    expect(startUserList).toHaveBeenCalledTimes(2);
    fireEvent.click(screen.getByRole('button', { name: '下载所选 2 条' }));
    await screen.findByTestId('user-download');
    expect(prepareUserNotes).toHaveBeenCalledWith(
      expect.objectContaining({ session_id: 'opaque:posted', note_ids: [card.id, second.id] }),
    );
  });
  it('retains the current page on next-page failure and retries', async () => {
    vi.mocked(nextUserPage)
      .mockRejectedValueOnce(new Error('临时网络失败'))
      .mockResolvedValueOnce(page([second], UserListKind.Posted, 2));
    renderUsers();
    await openUser();
    fireEvent.click(screen.getByLabelText('下一页用户笔记'));
    await screen.findByText('临时网络失败');
    expect(screen.getByText('第 1 页')).toBeInTheDocument();
    expect(screen.getByLabelText('选择用户笔记：发布第一条')).toBeInTheDocument();
    fireEvent.click(screen.getByLabelText('重试用户列表'));
    await screen.findByLabelText('选择用户笔记：发布第二条');
    expect(screen.getByText('第 2 页')).toBeInTheDocument();
  });
  it('restores page and selection after leaving the route', async () => {
    const view = renderUsers();
    await openUser();
    fireEvent.click(screen.getByLabelText('下一页用户笔记'));
    await screen.findByLabelText('选择用户笔记：发布第二条');
    fireEvent.click(screen.getByLabelText('全选本页用户笔记'));
    view.unmount();
    renderUsers(view.client);
    expect(await screen.findByLabelText('选择用户笔记：发布第二条')).toBeChecked();
    expect(screen.getByText('第 2 页')).toBeInTheDocument();
    expect(startUserList).toHaveBeenCalledTimes(1);
    expect(nextUserPage).toHaveBeenCalledTimes(1);
  });
  it('shows private collections as a failure instead of an empty collection', async () => {
    vi.mocked(startUserList).mockImplementation(async (input) => {
      if (input.kind === UserListKind.Collected) throw new Error('收藏未公开或无权限');
      return page([card]);
    });
    renderUsers();
    await openUser();
    fireEvent.click(screen.getByRole('tab', { name: '收藏笔记' }));
    await screen.findByText('收藏未公开或无权限');
    expect(screen.queryByText('暂无可见收藏笔记')).not.toBeInTheDocument();
    expect(screen.getByLabelText('下一页用户笔记')).toBeDisabled();
  });
  it('opens an author entry using its account and refreshes with a new snapshot', async () => {
    renderUsers(undefined, '/users?user=' + fixtureUserID + '&account=' + fixtureAccount.id);
    await screen.findByLabelText('选择用户笔记：发布第一条');
    const first = vi.mocked(startUserList).mock.calls[0][0];
    fireEvent.click(screen.getByLabelText('选择用户笔记：发布第一条'));
    fireEvent.click(screen.getByLabelText('刷新用户空间'));
    await waitFor(() => expect(startUserList).toHaveBeenCalledTimes(2));
    expect(vi.mocked(startUserList).mock.calls[1][0].request_id).not.toBe(first.request_id);
    expect(vi.mocked(startUserList).mock.calls[1][0].account_id).toBe(fixtureAccount.id);
    expect(await screen.findByLabelText('选择用户笔记：发布第一条')).not.toBeChecked();
    expect(getUserProfile).toHaveBeenLastCalledWith(
      expect.objectContaining({ refresh: true }),
      expect.any(AbortSignal),
    );
  });
  it('prevents expired list actions and displays a verified total only when present', async () => {
    vi.mocked(startUserList).mockResolvedValue({
      ...page([card], UserListKind.Posted, 1, true),
      total: 42,
      expires_at_ms: Date.now() - 1000,
    });
    renderUsers();
    await openUser();
    await screen.findByText('用户列表会话已过期，请刷新用户空间');
    expect(screen.getByText(/平台总数 42 条/)).toBeInTheDocument();
    expect(screen.getByLabelText('下一页用户笔记')).toBeDisabled();
    expect(screen.getByLabelText('选择用户笔记：发布第一条')).toBeDisabled();
  });
  it('reuses a prepared preview for the same opaque list session', async () => {
    renderUsers();
    await openUser();
    fireEvent.click(screen.getByLabelText('预览用户笔记：发布第一条'));
    await screen.findByTestId('user-preview');
    const dialog = document.querySelector('[role="dialog"]') as HTMLElement;
    fireEvent.click(within(dialog).getByLabelText('关闭'));
    fireEvent.click(screen.getByLabelText('下载用户笔记：发布第一条'));
    await screen.findByTestId('user-download');
    expect(prepareUserNotes).toHaveBeenCalledTimes(1);
  });
});

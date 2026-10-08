import { render, screen, fireEvent, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MemoryRouter, useLocation } from 'react-router';
import { beforeEach, it, expect, vi } from 'vitest';
import { ThemeProvider } from '@/app/theme/ThemeProvider';
import { ThemeMode, type WorkspaceSnapshot } from '@/shared/contracts';
import { fixtureAccount } from '@/test/fixtures';
import { getWorkspaceSnapshot } from '@/shared/bridge';
import { listAccounts } from '@/features/accounts/api';
import { Component } from './route';
vi.mock('@/shared/bridge', () => ({
  getWorkspaceSnapshot: vi.fn(),
  openDownloadDirectory: vi.fn(),
}));
vi.mock('@/features/accounts/api', () => ({ listAccounts: vi.fn() }));
const snapshot: WorkspaceSnapshot = {
  sampled_at_ms: 1791000000000,
  day_start_ms: 0,
  day_end_ms: 0,
  counts: {
    note_total: 120,
    download_active: 2,
    download_attention: 3,
    download_today_succeeded: 4,
    parse_active: 0,
  },
  recent_notes: [],
  task_highlights: [],
  recent_completed: [],
};
function Location() {
  const location = useLocation();
  return <span data-testid="home-location">{location.pathname + location.search}</span>;
}
function renderHome() {
  render(
    <QueryClientProvider
      client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
    >
      <ThemeProvider mode={ThemeMode.ThemeLight}>
        <MemoryRouter>
          <Component />
          <Location />
        </MemoryRouter>
      </ThemeProvider>
    </QueryClientProvider>,
  );
}
beforeEach(() => {
  vi.mocked(getWorkspaceSnapshot).mockResolvedValue(snapshot);
  vi.mocked(listAccounts).mockResolvedValue([fixtureAccount]);
});
it('shows real metrics and opens the matching filtered task scope', async () => {
  renderHome();
  await screen.findByText('120');
  expect(screen.getByRole('link', { name: /需处理下载/ })).toHaveAttribute(
    'href',
    '/downloads?group=attention',
  );
  fireEvent.click(screen.getByRole('link', { name: /进行中任务/ }));
  expect(screen.getByTestId('home-location')).toHaveTextContent('/downloads?group=active');
  expect(getWorkspaceSnapshot).toHaveBeenCalledTimes(1);
  expect(screen.getByRole('link', { name: /今日完成/ })).toHaveAttribute(
    'href',
    expect.stringMatching(/^\/downloads\?group=finished&state=6&since=/),
  );
  expect(screen.getByRole('link', { name: /已完成任务/ })).toHaveAttribute(
    'href',
    '/downloads?group=finished',
  );
  expect(screen.queryByRole('link', { name: /下载历史/ })).not.toBeInTheDocument();
});
it('keeps the last successful sample when manual refresh fails', async () => {
  renderHome();
  await screen.findByText('120');
  vi.mocked(getWorkspaceSnapshot).mockRejectedValueOnce(new Error('读取失败'));
  fireEvent.click(screen.getByLabelText('刷新概览'));
  await screen.findByText('刷新失败，保留上次概览');
  expect(screen.getByText('120')).toBeInTheDocument();
  await waitFor(() => expect(getWorkspaceSnapshot).toHaveBeenCalledTimes(2));
});
it('offers explicit task shortcuts and no promotional title', async () => {
  renderHome();
  await screen.findByText('120');
  expect(screen.getByRole('button', { name: /解析链接/ })).toBeInTheDocument();
  fireEvent.click(screen.getByRole('button', { name: /打开用户空间/ }));
  expect(screen.getByTestId('home-location')).toHaveTextContent('/users');
  expect(screen.queryByRole('heading', { level: 1 })).not.toBeInTheDocument();
  expect(listAccounts).toHaveBeenCalledTimes(1);
});

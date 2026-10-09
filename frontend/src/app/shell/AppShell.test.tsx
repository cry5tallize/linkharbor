import { act, fireEvent, render, screen, waitFor } from '@testing-library/react';
import { createMemoryRouter, RouterProvider } from 'react-router';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { App, Drawer, Image, Modal } from 'antd';
import { useEffect } from 'react';
import type { ReactNode } from 'react';
import { ThemeProvider } from '@/app/theme/ThemeProvider';
import { BootstrapContext } from '@/app/bootstrap-context';
import { ThemeMode } from '@/shared/contracts';
import { fixtureBootstrap, fixtureAccount } from '@/test/fixtures';
import { listAccounts } from '@/features/accounts/api';
import { AppShell } from './AppShell';
import { resetNavigationSession } from './navigation-session';
import { AppModal } from '@/shared/components/AppModal';
import {
  maximizeWindow,
  isWindowMaximised,
  subscribeWindowState,
  closeWindow,
  minimizeWindow,
} from '@/shared/bridge';

vi.mock('@/shared/bridge', () => ({
  maximizeWindow: vi.fn(),
  isWindowMaximised: vi.fn(),
  subscribeWindowState: vi.fn(),
  minimizeWindow: vi.fn(),
  closeWindow: vi.fn(),
}));
vi.mock('@/features/accounts/api', () => ({ listAccounts: vi.fn() }));
beforeEach(() => {
  resetNavigationSession();
  vi.mocked(minimizeWindow).mockResolvedValue(undefined);
  vi.mocked(closeWindow).mockResolvedValue(undefined);
  vi.mocked(maximizeWindow).mockResolvedValue(undefined);
  vi.mocked(isWindowMaximised).mockResolvedValue(false);
  vi.mocked(subscribeWindowState).mockReturnValue(vi.fn());
  vi.mocked(listAccounts).mockResolvedValue([fixtureAccount]);
});
function renderShell(initial = '/parse', overlays?: ReactNode) {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const router = createMemoryRouter([{ path: '*', Component: AppShell }], {
    initialEntries: [initial],
  });
  const view = render(
    <QueryClientProvider client={client}>
      <BootstrapContext value={fixtureBootstrap}>
        <ThemeProvider mode={ThemeMode.ThemeLight}>
          <RouterProvider router={router} />
          {overlays}
        </ThemeProvider>
      </BootstrapContext>
    </QueryClientProvider>,
  );
  return { ...view, router };
}
function ChromeNotices() {
  const { message, notification } = App.useApp();
  useEffect(() => {
    void message.open({ key: 'chrome-message', content: '任务已创建', duration: 0 });
    notification.open({ key: 'chrome-notification', title: '下载已完成', duration: 0 });
    return () => {
      message.destroy('chrome-message');
      notification.destroy('chrome-notification');
    };
  }, [message, notification]);
  return null;
}
describe('native titlebar commands', () => {
  it('blocks business navigation during a modal while preserving native window controls', async () => {
    renderShell(
      '/parse',
      <AppModal open title="确认操作" footer={null}>
        内容
      </AppModal>,
    );
    await screen.findByText('确认操作');
    expect(screen.getByLabelText('打开用户空间')).toBeDisabled();
    expect(screen.getByLabelText('收起导航')).toBeDisabled();
    expect(screen.getByLabelText('最小化')).toBeEnabled();
    expect(screen.getAllByLabelText('关闭')[0]).toBeEnabled();
  });
  it('accepts a full user link without putting its access token in navigation', async () => {
    const view = renderShell('/parse');
    fireEvent.click(screen.getByLabelText('打开用户空间'));
    const input = await screen.findByLabelText('快速打开用户链接或ID');
    fireEvent.change(input, {
      target: {
        value:
          'https://www.xiaohongshu.com/user/profile/aaaaaaaaaaaaaaaaaaaaaaaa?xsec_token=private',
      },
    });
    fireEvent.submit(input.closest('form')!);
    await waitFor(() => expect(view.router.state.location.pathname).toBe('/users'));
    expect(view.router.state.location.search).toBe('?user=aaaaaaaaaaaaaaaaaaaaaaaa');
  });
  it('places the titlebar above the workspace body and navigates inside app history', async () => {
    const view = renderShell('/search');
    const shell = view.container.querySelector('.desktop-shell')!;
    expect(screen.queryByRole('link', { name: '下载历史' })).not.toBeInTheDocument();
    expect(screen.getByRole('link', { name: '下载任务' })).toBeInTheDocument();
    expect(shell.firstElementChild).toHaveClass('titlebar');
    expect(shell.children[1]).toHaveClass('desktop-body');
    expect(shell.children[1].querySelector('.sidebar-brand')).toBeInTheDocument();
    expect(screen.getByLabelText('后退')).toBeDisabled();
    await act(() => view.router.navigate('/users'));
    expect(view.container.querySelector('.titlebar-label')).toHaveTextContent('用户空间');
    await act(() =>
      view.router.navigate('/users?user=aaaaaaaaaaaaaaaaaaaaaaaa', { replace: true }),
    );
    fireEvent.click(screen.getByLabelText('后退'));
    await waitFor(() => expect(view.router.state.location.pathname).toBe('/search'));
    expect(screen.getByLabelText('后退')).toBeDisabled();
    fireEvent.click(screen.getByLabelText('前进'));
    await waitFor(() => expect(view.router.state.location.pathname).toBe('/users'));
  });
  it('places messages and top notifications below the titlebar', async () => {
    const view = renderShell('/history', <ChromeNotices />);
    await screen.findByText('任务已创建');
    await screen.findByText('下载已完成');
    const height = Number.parseFloat(
      getComputedStyle(view.container.querySelector('.titlebar')!).height,
    );
    for (const selector of ['.ant-message', '.ant-notification-topRight']) {
      expect(
        Number.parseFloat(
          getComputedStyle(document.querySelector(selector)!).getPropertyValue(
            '--notification-top',
          ),
        ),
      ).toBeGreaterThanOrEqual(height);
    }
  });
  it('keeps modal masks and image preview controls below the native titlebar', async () => {
    const view = renderShell(
      '/history',
      <>
        <Modal open title="记录说明" footer={null}>
          说明
        </Modal>
        <Image.PreviewGroup
          preview={{ open: true }}
          items={['https://cdn.example.test/preview.png']}
        />
      </>,
    );
    await screen.findByText('记录说明');
    const height = getComputedStyle(view.container.querySelector('.titlebar')!).height;
    await waitFor(() => expect(document.querySelector('.ant-image-preview')).toBeInTheDocument());
    for (const selector of ['.ant-modal-wrap', '.ant-modal-mask', '.ant-image-preview']) {
      expect(getComputedStyle(document.querySelector(selector)!).top).toBe(height);
    }
  });
  it('keeps native controls above body-mounted drawers and reserves the titlebar height', async () => {
    const view = renderShell(
      '/history',
      <Drawer open title="下载记录详情" onClose={() => undefined}>
        <Drawer open title="更多下载选项" onClose={() => undefined} />
      </Drawer>,
    );
    await screen.findByText('更多下载选项');
    const titlebar = view.container.querySelector('.titlebar')!;
    const titlebarStyle = getComputedStyle(titlebar);
    const drawers = [...document.querySelectorAll<HTMLElement>('.ant-drawer')];
    expect(drawers).toHaveLength(2);
    expect(
      drawers.every((drawer) => !view.container.querySelector('.desktop-shell')!.contains(drawer)),
    ).toBe(true);
    const highestDrawer = Math.max(
      ...drawers.map((drawer) => Number(getComputedStyle(drawer).zIndex) || 0),
    );
    expect(highestDrawer).toBeGreaterThanOrEqual(1000);
    expect(Number(titlebarStyle.zIndex) || 0).toBeGreaterThan(highestDrawer);
    expect(titlebarStyle.position).toBe('relative');
    expect(titlebarStyle.height).toBe('48px');
    for (const drawer of drawers) expect(getComputedStyle(drawer).top).toBe(titlebarStyle.height);
    fireEvent.click(view.container.querySelector<HTMLButtonElement>('[aria-label="最小化"]')!);
    fireEvent.click(view.container.querySelector<HTMLButtonElement>('[aria-label="关闭"]')!);
    expect(minimizeWindow).toHaveBeenCalledTimes(1);
    expect(closeWindow).toHaveBeenCalledTimes(1);
  });
  it('preserves separate user-space scroll positions and highlights its navigation', async () => {
    const first = '/users?user=aaaaaaaaaaaaaaaaaaaaaaaa&account=account';
    const second = '/users?user=bbbbbbbbbbbbbbbbbbbbbbbb&account=account';
    const view = renderShell(first);
    const content = view.container.querySelector('.page-content') as HTMLElement;
    expect(screen.getByRole('link', { name: '用户空间' })).toHaveAttribute('aria-current', 'page');
    await act(async () => {
      await new Promise((resolve) => requestAnimationFrame(resolve));
    });
    content.scrollTop = 200;
    await act(() => view.router.navigate(second));
    await waitFor(() => expect(content.scrollTop).toBe(0));
    content.scrollTop = 40;
    await act(() => view.router.navigate(first));
    await waitFor(() => expect(content.scrollTop).toBe(200));
  });
  it('toggles maximisation from the title text and updates the restore control', async () => {
    const view = renderShell();
    await waitFor(() => expect(isWindowMaximised).toHaveBeenCalled());
    vi.mocked(isWindowMaximised).mockResolvedValue(true);
    fireEvent.doubleClick(view.container.querySelector('.titlebar-label')!);
    await waitFor(() => expect(maximizeWindow).toHaveBeenCalledTimes(1));
    expect(await screen.findByRole('button', { name: '还原' })).toBeInTheDocument();
    vi.mocked(isWindowMaximised).mockResolvedValue(false);
    fireEvent.doubleClick(view.container.querySelector('.titlebar')!);
    await waitFor(() => expect(maximizeWindow).toHaveBeenCalledTimes(2));
    expect(await screen.findByRole('button', { name: '最大化' })).toBeInTheDocument();
  });
  it('ignores double clicks on window controls and side navigation controls', async () => {
    renderShell();
    fireEvent.doubleClick(screen.getByRole('button', { name: '关闭' }));
    fireEvent.doubleClick(screen.getByRole('button', { name: '收起导航' }));
    expect(maximizeWindow).not.toHaveBeenCalled();
    expect(closeWindow).not.toHaveBeenCalled();
  });
  it('uses the supplied brand artwork and preserves navigation when collapsed', async () => {
    renderShell();
    expect(screen.getByRole('img', { name: 'XHS Desktop' })).toHaveAttribute(
      'src',
      expect.stringContaining('icon.webp'),
    );
    expect(screen.getByRole('link', { name: '解析笔记' })).toHaveAttribute('aria-current', 'page');
    fireEvent.click(screen.getByRole('button', { name: '收起导航' }));
    expect(localStorage.getItem('xhs.sidebar.collapsed')).toBe('true');
    fireEvent.click(screen.getByRole('link', { name: '笔记库' }));
    await waitFor(() =>
      expect(screen.getByRole('link', { name: '笔记库' })).toHaveAttribute('aria-current', 'page'),
    );
    expect(screen.getByRole('link', { name: '解析笔记' })).not.toHaveAttribute('aria-current');
    expect(screen.getByRole('link', { name: '账号管理' })).toBeInTheDocument();
  });
});

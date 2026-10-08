import { act, render, screen, fireEvent } from '@testing-library/react';
import { createMemoryRouter, RouterProvider } from 'react-router';
import { it, expect } from 'vitest';
import { ThemeProvider } from '@/app/theme/ThemeProvider';
import { ThemeMode } from '@/shared/contracts';
import { UnsavedSettingsGuard } from './UnsavedSettingsGuard';
it('blocks leaving dirty preferences and permits an explicit discard', async () => {
  const router = createMemoryRouter(
    [
      { path: '/settings', element: <UnsavedSettingsGuard dirty /> },
      { path: '/notes', element: <div>笔记库内容</div> },
    ],
    { initialEntries: ['/settings'] },
  );
  render(
    <ThemeProvider mode={ThemeMode.ThemeLight}>
      <RouterProvider router={router} />
    </ThemeProvider>,
  );
  await act(() => router.navigate('/notes'));
  await screen.findByText('有未保存的设置');
  expect(router.state.location.pathname).toBe('/settings');
  fireEvent.click(screen.getByText('继续编辑'));
  await act(() => router.navigate('/notes'));
  fireEvent.click(await screen.findByText('放弃更改并离开'));
  await screen.findByText('笔记库内容');
  expect(router.state.location.pathname).toBe('/notes');
});

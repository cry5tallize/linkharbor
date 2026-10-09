import { act, render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { MemoryRouter } from 'react-router';
import { afterEach, beforeEach, expect, it, vi } from 'vitest';
import { ThemeProvider } from '@/app/theme/ThemeProvider';
import { ThemeMode, CollectionState } from '@/shared/contracts';
import { fixtureJob } from '@/test/fixtures';
import { getCollection } from '@/features/parsing/api';
import { reparseFeedback } from '@/shared/reparse-feedback-store';
import { ReparseMessageSync } from './ReparseMessageSync';
vi.mock('@/features/parsing/api', () => ({ getCollection: vi.fn() }));
beforeEach(() => reparseFeedback.clear());
afterEach(() => reparseFeedback.clear());
function mount() {
  const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
  const view = render(
    <QueryClientProvider client={client}>
      <ThemeProvider mode={ThemeMode.ThemeLight}>
        <MemoryRouter>
          <ReparseMessageSync />
        </MemoryRouter>
      </ThemeProvider>
    </QueryClientProvider>,
  );
  return { ...view, client };
}
it('updates one message from progress to completion and stops watching', async () => {
  vi.mocked(getCollection).mockResolvedValue({
    ...fixtureJob,
    state: CollectionState.Running,
    completed: 1,
    discovered: 2,
  });
  reparseFeedback.begin('batch', 2);
  reparseFeedback.accepted('batch', ['job'], 0);
  const { client } = mount();
  await screen.findByText('1 / 2');
  expect(document.querySelectorAll('.reparse-message')).toHaveLength(1);
  vi.mocked(getCollection).mockResolvedValue({ ...fixtureJob, completed: 2 });
  await act(async () => {
    await client.invalidateQueries({ queryKey: ['reparse-feedback'] });
  });
  await screen.findByText('重新解析完成');
  expect(document.querySelectorAll('.reparse-message')).toHaveLength(1);
  expect(reparseFeedback.snapshot()).toHaveLength(0);
});
it('releases feedback and polling queries on shutdown', async () => {
  vi.mocked(getCollection).mockResolvedValue({
    ...fixtureJob,
    state: CollectionState.Paused,
    completed: 0,
  });
  reparseFeedback.begin('paused', 1);
  reparseFeedback.accepted('paused', ['job'], 0);
  const view = mount();
  await screen.findByText('重解析未全部完成');
  expect(screen.getByText('查看任务')).toBeInTheDocument();
  view.unmount();
  await waitFor(() =>
    expect(view.client.getQueryCache().findAll({ queryKey: ['reparse-feedback'] })).toHaveLength(0),
  );
  expect(reparseFeedback.snapshot()).toHaveLength(0);
});

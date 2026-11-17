import { render, screen, waitFor } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { describe, expect, it, vi } from 'vitest';
import type { LibraryWork } from '@/shared/contracts';
import { LocalNoteDrawer } from './LocalNoteDrawer';
import { getDownloadTask } from './api';

vi.mock('./api', () => ({ getDownloadTask: vi.fn() }));
vi.mock('@/features/parsing/NotePreview', () => ({
  NotePreview: ({ snapshotID, contentOnly }: { snapshotID: string; contentOnly: boolean }) => (
    <div>
      保留的正文：{snapshotID}
      {contentOnly ? ' · 全文' : ''}
    </div>
  ),
}));

describe('local note content', () => {
  it('opens the retained download snapshot without looking up the current library note', async () => {
    vi.mocked(getDownloadTask).mockResolvedValue({ snapshot_id: 'retained-snapshot' } as Awaited<
      ReturnType<typeof getDownloadTask>
    >);
    const work = {
      note_id: 'removed-from-notes',
      media: [{ task_id: 'saved-task' }],
    } as LibraryWork;
    const client = new QueryClient({ defaultOptions: { queries: { retry: false } } });
    render(
      <QueryClientProvider client={client}>
        <LocalNoteDrawer work={work} onClose={() => undefined} />
      </QueryClientProvider>,
    );
    expect(await screen.findByText('保留的正文：retained-snapshot · 全文')).toBeInTheDocument();
    await waitFor(() =>
      expect(getDownloadTask).toHaveBeenCalledWith('saved-task', expect.any(AbortSignal)),
    );
  });
});

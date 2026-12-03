import { fireEvent, render, screen, waitFor, within } from '@testing-library/react';
import { QueryClient, QueryClientProvider } from '@tanstack/react-query';
import { ConfigProvider } from 'antd';
import { MemoryRouter } from 'react-router';
import { beforeEach, expect, it, vi } from 'vitest';
import { ThemeProvider } from '@/app/theme/ThemeProvider';
import { ThemeMode } from '@/shared/contracts';
import {
  fixtureAccount,
  fixtureCollectionConfig,
  fixtureDownloadConfig,
  fixtureItem,
  fixtureJob,
  fixtureNoteID,
} from '@/test/fixtures';
import { ParseWorkspace } from './Workspace';
import {
  startCollection,
  getCollectionDefaults,
  listAccounts,
  getCollection,
  getCollectionItems,
} from './api';
import {
  getParseDownloadDefaults,
  previewConfiguredPlans,
  createConfiguredTasks,
} from '@/shared/bridge';
vi.mock('./api', () => ({
  startCollection: vi.fn(),
  getCollectionDefaults: vi.fn(),
  listAccounts: vi.fn(),
  listCollections: vi.fn(async () => []),
  getCollection: vi.fn(),
  getCollectionItems: vi.fn(),
  getCollectionSources: vi.fn(async () => []),
  pauseCollection: vi.fn(),
  resumeCollection: vi.fn(),
  retryCollection: vi.fn(),
  cancelCollection: vi.fn(),
}));
vi.mock('@/shared/bridge', () => ({
  getParseDownloadDefaults: vi.fn(),
  saveParseDownloadDefaults: vi.fn(),
  listDownloadPresets: vi.fn(async () => []),
  previewConfiguredPlans: vi.fn(),
  createConfiguredTasks: vi.fn(),
  ensureNoteCovers: vi.fn(async () => undefined),
  openAuthorProfile: vi.fn(),
  getMediaCandidates: vi.fn(),
  chooseOutputDirectory: vi.fn(),
}));
vi.mock('@/features/notes/NoteContent', () => ({
  NoteContent: ({ snapshotID }: { snapshotID: string }) => (
    <div data-testid="note-content">{snapshotID}</div>
  ),
}));
vi.mock('@/features/downloads/NoteConfigEditor', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@/features/downloads/NoteConfigEditor')>()),
  NoteConfigModal: ({
    onApply,
    onClose,
    value,
  }: {
    onApply: (value: unknown) => void;
    onClose: () => void;
    value: unknown;
  }) => (
    <div role="dialog">
      <button
        onClick={() => {
          onApply(value);
          onClose();
        }}
      >
        应用配置
      </button>
    </div>
  ),
}));
function mount(path = '/parse?job=job') {
  render(
    <QueryClientProvider
      client={new QueryClient({ defaultOptions: { queries: { retry: false } } })}
    >
      <ThemeProvider mode={ThemeMode.ThemeLight}>
        <ConfigProvider theme={{ token: { motion: false } }}>
          <MemoryRouter initialEntries={[path]}>
            <ParseWorkspace />
          </MemoryRouter>
        </ConfigProvider>
      </ThemeProvider>
    </QueryClientProvider>,
  );
}
beforeEach(() => {
  vi.mocked(getCollectionDefaults).mockResolvedValue(fixtureCollectionConfig);
  vi.mocked(listAccounts).mockResolvedValue([fixtureAccount]);
  vi.mocked(getParseDownloadDefaults).mockResolvedValue(fixtureDownloadConfig());
  vi.mocked(getCollection).mockResolvedValue(fixtureJob);
  vi.mocked(startCollection).mockResolvedValue(fixtureJob);
  vi.mocked(getCollectionItems).mockResolvedValue({
    items: [fixtureItem],
    has_more: false,
    next_ordinal: 0,
  });
  vi.mocked(previewConfiguredPlans).mockImplementation(async (entries) =>
    entries.map((entry) => ({
      snapshot_id: entry.snapshot_id,
      hash: 'plan-hash',
      error: '',
      plan: {
        snapshot_id: entry.snapshot_id,
        note_id: fixtureNoteID,
        title: '笔记',
        directory: 'notes',
        files: [],
        known_bytes: 0,
        unknown_sizes: 0,
        warnings: [],
      },
    })),
  );
  vi.mocked(createConfiguredTasks).mockResolvedValue({
    id: 'batch',
    task_ids: ['task'],
    created_at_ms: 1,
  });
});
it('keeps input visible with a single result and only one submit command', async () => {
  mount('/parse?job=constant-input');
  await screen.findByLabelText('选择解析笔记：解析结果');
  expect(screen.getByRole('textbox', { name: '笔记链接输入' })).toBeVisible();
  expect(screen.queryByText('用户主页')).not.toBeInTheDocument();
  expect(screen.queryByText(/下载已加载结果/)).not.toBeInTheDocument();
  const submit = screen.getByRole('button', { name: /下载所选 1 条/ });
  await waitFor(() => expect(submit).toBeEnabled());
  fireEvent.click(submit);
  await waitFor(() => expect(createConfiguredTasks).toHaveBeenCalledTimes(1));
  expect(vi.mocked(createConfiguredTasks).mock.calls[0][0][0]).toMatchObject({
    snapshot_id: fixtureItem.snapshot_id,
    expected_plan_hash: 'plan-hash',
  });
});
it('opens full detail in a modal without changing selection', async () => {
  mount('/parse?job=modal-detail');
  const selected = await screen.findByLabelText('选择解析笔记：解析结果');
  expect(selected).toBeChecked();
  fireEvent.click(screen.getByRole('button', { name: '查看详情' }));
  const dialog = await screen.findByRole('dialog');
  expect(within(dialog).getByTestId('note-content')).toHaveTextContent(fixtureItem.snapshot_id);
  expect(selected).toBeChecked();
  expect(screen.getByRole('textbox', { name: '笔记链接输入' })).toBeVisible();
});

it('shows results after submitting a batch without hiding or clearing the input', async () => {
  mount('/parse');
  const input = await screen.findByRole('textbox', { name: '笔记链接输入' });
  const text = [
    'https://www.xiaohongshu.com/explore/' + fixtureNoteID,
    'https://www.xiaohongshu.com/explore/' + 'c'.repeat(24),
  ].join('\n');
  fireEvent.change(input, { target: { value: text } });
  const parse = screen.getByRole('button', { name: /解析$/ });
  await waitFor(() => expect(parse).toBeEnabled());
  fireEvent.click(parse);
  const result = await screen.findByLabelText('选择解析笔记：解析结果');
  expect(result).toBeChecked();
  expect(input).toHaveValue(text);
  expect(input).not.toBeDisabled();
});

it('opens batch settings on demand and updates the download plan without resetting results', async () => {
  mount('/parse?job=download-settings');
  const result = await screen.findByLabelText('选择解析笔记：解析结果');
  expect(screen.queryByRole('combobox', { name: '下载预设' })).not.toBeInTheDocument();
  fireEvent.click(screen.getByRole('button', { name: /本次下载设置/ }));
  const dialog = await screen.findByRole('dialog');
  expect(within(dialog).getByText('本次解析下载配置')).toBeInTheDocument();
  const saveText = within(dialog).getByRole('checkbox', { name: '笔记正文' });
  expect(saveText).not.toBeChecked();
  fireEvent.click(saveText);
  fireEvent.click(within(dialog).getByRole('button', { name: /完\s*成/ }));
  await waitFor(() => expect(dialog).not.toBeInTheDocument());
  expect(result).toBeInTheDocument();
  expect(result).toBeChecked();
  await waitFor(() =>
    expect(previewConfiguredPlans).toHaveBeenLastCalledWith(
      [
        expect.objectContaining({
          config: expect.objectContaining({
            media: expect.objectContaining({ text: true }),
          }),
        }),
      ],
      expect.any(AbortSignal),
    ),
  );
});

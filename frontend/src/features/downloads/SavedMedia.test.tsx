import { fireEvent, render, screen, waitFor } from '@testing-library/react';
import { describe, expect, it, vi } from 'vitest';
import { ThemeProvider } from '@/app/theme/ThemeProvider';
import {
  ItemState,
  MediaKind,
  ThemeMode,
  type DownloadItem,
  type DownloadTask,
} from '@/shared/contracts';
import { SavedMedia } from './SavedMedia';
import { openDownloadFile } from './api';
import { MemoryRouter } from 'react-router';

vi.mock('./api', () => ({
  downloadMediaURL: (taskID: string, itemID: string, thumb = false) =>
    '/download-media/' + taskID + '/' + itemID + (thumb ? '?thumb=1' : ''),
  openDownloadFile: vi.fn(async () => undefined),
}));
const image = {
  id: 'image',
  kind: MediaKind.MediaImage,
  asset_key: 'static',
  state: ItemState.ItemSucceeded,
  representation: { width: 640, height: 360 },
  result: { relative_path: 'note/image.jpg', bytes: 1024 },
} as DownloadItem;
const motion = {
  id: 'motion',
  kind: MediaKind.MediaMotion,
  asset_key: 'motion',
  state: ItemState.ItemSucceeded,
  representation: { codec_group: 'EF1' },
  result: { relative_path: 'note/motion.mp4', bytes: 2048 },
} as DownloadItem;
const task = {
  id: 'task',
  live_pairs: [{ image_index: 1, static_keys: ['static'], motion_keys: ['motion'] }],
} as DownloadTask;
function renderMedia(initialFileID?: string) {
  return render(
    <ThemeProvider mode={ThemeMode.ThemeLight}>
      <MemoryRouter>
        <SavedMedia task={task} items={[image, motion]} initialFileID={initialFileID} />
      </MemoryRouter>
    </ThemeProvider>,
  );
}
describe('saved local media', () => {
  it('loads the saved image and switches to its paired motion without using original URLs', () => {
    const { container } = renderMedia();
    expect(screen.getByRole('img', { name: '已保存图片' })).toHaveAttribute(
      'src',
      '/download-media/task/image',
    );
    fireEvent.click(screen.getByRole('button', { name: /播放实况/ }));
    expect(container.querySelector('video')).toHaveAttribute('src', '/download-media/task/motion');
    expect(screen.getByRole('button', { name: '上一个下载文件' })).toBeEnabled();
  });
  it('opens the selected file with the system app after a playback failure', async () => {
    const { container } = renderMedia('motion');
    fireEvent.error(container.querySelector('video')!);
    expect(screen.getByText('文件不可用或格式不支持内置预览')).toBeInTheDocument();
    fireEvent.click(screen.getAllByRole('button', { name: /系统打开/ })[0]);
    await waitFor(() => expect(openDownloadFile).toHaveBeenCalledWith('task', 'motion'));
  });
  it('supports preview arrow navigation without intercepting playback controls', () => {
    const { container } = renderMedia();
    fireEvent.keyDown(screen.getByLabelText('媒体预览'), { key: 'ArrowRight' });
    expect(container.querySelector('video')).toHaveAttribute('src', '/download-media/task/motion');
    fireEvent.keyDown(container.querySelector('video')!, { key: 'ArrowLeft' });
    expect(container.querySelector('video')).toHaveAttribute('src', '/download-media/task/motion');
    fireEvent.keyDown(screen.getByLabelText('媒体预览'), { key: 'ArrowLeft' });
    expect(screen.getByRole('img', { name: '已保存图片' })).toBeInTheDocument();
  });
});

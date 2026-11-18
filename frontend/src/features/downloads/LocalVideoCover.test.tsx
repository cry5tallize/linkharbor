import { act, render, screen } from '@testing-library/react';
import { expect, it } from 'vitest';
import { touchCovers } from '@/shared/cover-store';
import { LocalVideoCover } from './LocalVideoCover';

it('uses the local cover endpoint without opening a video, and reloads when the cover changes', () => {
  const { container } = render(
    <LocalVideoCover taskID="task" fileID="file" noteID="note-test" title="Video cover" />,
  );
  const img = screen.getByRole('img', { name: 'Video cover' });
  const initial = img.getAttribute('src');
  expect(initial).toMatch(/^\/download-media\/task\/file\?thumb=1&v=/);
  expect(container.querySelector('video')).toBeNull();
  act(() => touchCovers('note-test'));
  expect(img.getAttribute('src')).not.toBe(initial);
  expect(container.querySelector('video')).toBeNull();
});

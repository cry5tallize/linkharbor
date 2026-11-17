import { describe, expect, it } from 'vitest';
import { MediaKind, type LibraryMedia } from '@/shared/contracts';
import { mediaSlides, slideMedia } from './media-slides';

const file = (id: string, kind: MediaKind, image_index: number | null = null) =>
  ({ id, kind, image_index, task_id: 'task' }) as LibraryMedia;

describe('local media slide selection', () => {
  it('keeps ordinary video and image slides when no motion ID was requested', () => {
    for (const kind of [MediaKind.MediaVideo, MediaKind.MediaImage, MediaKind.MediaMotion]) {
      const media = file('plain', kind);
      const slide = mediaSlides([media])[0];
      expect(slideMedia(slide)).toBe(media);
      expect(slideMedia(slide, '')).toBe(media);
      expect(slideMedia(slide, 'stale-id')).toBe(media);
    }
  });
  it('switches to motion only when the paired motion exists and matches', () => {
    const still = file('still', MediaKind.MediaImage, 0);
    const motion = file('motion', MediaKind.MediaMotion, 0);
    const [slide] = mediaSlides([motion, still]);
    expect(slideMedia(slide)).toBe(still);
    expect(slideMedia(slide, 'motion')).toBe(motion);
    expect(slideMedia(slide, 'unknown')).toBe(still);
  });
});

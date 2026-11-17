import { MediaKind, type LibraryMedia } from '@/shared/contracts';

export type MediaSlide = {
  key: string;
  still?: LibraryMedia;
  motion?: LibraryMedia;
  media: LibraryMedia;
};

/** Pair matching image indices, preferring the same download. Keep every file reachable. */
export function mediaSlides(media: LibraryMedia[]): MediaSlide[] {
  const paired = new Map<string, LibraryMedia>();
  const used = new Set<string>();
  for (const still of media.filter((item) => item.kind === MediaKind.MediaImage)) {
    if (still.image_index == null) continue;
    const candidates = media.filter(
      (item) =>
        item.kind === MediaKind.MediaMotion &&
        item.image_index === still.image_index &&
        !used.has(item.id),
    );
    const motion = candidates.find((item) => item.task_id === still.task_id) || candidates[0];
    if (motion) {
      paired.set(still.id, motion);
      used.add(motion.id);
    }
  }
  return media
    .filter((item) => !used.has(item.id))
    .map((item) => ({
      key: item.id,
      media: item,
      still: item.kind === MediaKind.MediaImage ? item : undefined,
      motion: paired.get(item.id),
    }));
}

export function slideMedia(slide: MediaSlide, mediaID?: string) {
  return slide.motion && slide.motion.id === mediaID ? slide.motion : slide.media;
}

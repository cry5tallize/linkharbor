import {
  LibraryMediaFilter,
  LibrarySortOrder,
  LibraryAuthorSort,
  LibraryWorkKind,
  MediaKind,
  Platform,
  type LibraryMedia,
  type LibraryWork,
} from '@/shared/contracts';
import { platformLabels } from '@/shared/contracts/labels';

export const mediaFilterLabels: Record<LibraryMediaFilter, string> = {
  [LibraryMediaFilter.FilterAll]: '全部',
  [LibraryMediaFilter.FilterImages]: '图片',
  [LibraryMediaFilter.FilterVideos]: '视频',
  [LibraryMediaFilter.FilterMotions]: '实况',
};

export const fileSortLabels: Record<LibrarySortOrder, string> = {
  [LibrarySortOrder.SortRecent]: '最近下载',
  [LibrarySortOrder.SortOldest]: '最早下载',
  [LibrarySortOrder.SortLargest]: '占用最大',
};

export const authorSortLabels: Record<LibraryAuthorSort, string> = {
  [LibraryAuthorSort.AuthorRecent]: '最近下载',
  [LibraryAuthorSort.AuthorWorks]: '作品最多',
};

export const libraryPlatformOptions = [
  { value: Platform.Unknown, label: '全部平台' },
  { value: Platform.XHS, label: platformLabels[Platform.XHS] },
  { value: Platform.Kuaishou, label: platformLabels[Platform.Kuaishou] },
];

export function workKindLabel(kind: LibraryWorkKind) {
  switch (kind) {
    case LibraryWorkKind.WorkVideo:
      return '视频';
    case LibraryWorkKind.WorkMotion:
      return '实况';
    default:
      return '图片';
  }
}

export function mediaKindLabel(kind: MediaKind) {
  switch (kind) {
    case MediaKind.MediaVideo:
      return '视频';
    case MediaKind.MediaMotion:
      return '实况';
    case MediaKind.MediaImage:
      return '图片';
    default:
      return '媒体';
  }
}

export function isImageMedia(media: LibraryMedia) {
  return media.kind === MediaKind.MediaImage;
}

export function isVideoMedia(media: LibraryMedia) {
  return media.kind === MediaKind.MediaVideo;
}

export function isMotionMedia(media: LibraryMedia) {
  return media.kind === MediaKind.MediaMotion;
}

/** The card cover: the chosen image, or the first image as a fallback. */
export function workCover(work: LibraryWork) {
  const media = work.media ?? [];
  const chosen = media.find((item) => item.id === work.cover_media_id);
  if (chosen && isImageMedia(chosen)) return chosen;
  return media.find(isImageMedia);
}

/** The card's representative media: video for video works, still otherwise. */
export function workDisplayMedia(work: LibraryWork) {
  const media = work.media ?? [];
  if (work.kind === LibraryWorkKind.WorkVideo) {
    return media.find(isVideoMedia) || workCover(work) || media[0];
  }
  if (work.kind === LibraryWorkKind.WorkMotion) {
    return workCover(work) || media.find(isMotionMedia) || media[0];
  }
  return workCover(work) || media[0];
}

/**
 * Cards follow the media's own aspect ratio. A portrait video therefore gets a
 * portrait card; the frontend adapts to the file, never the other way around.
 */
export function workCardRatio(work: LibraryWork) {
  const display = workDisplayMedia(work);
  if (display?.width && display.height) return display.width / display.height;
  const cover = workCover(work);
  if (cover?.width && cover.height) return cover.width / cover.height;
  return work.kind === LibraryWorkKind.WorkVideo ? 9 / 16 : 4 / 5;
}

export function workBadge(work: LibraryWork) {
  if (work.video_count > 0) return '视频';
  if (work.motion_count > 0) return '实况';
  if (work.image_count > 1) return work.image_count + ' 张';
  return '';
}

export function workMediaLabel(work: LibraryWork) {
  const parts = [];
  if (work.image_count > 0) parts.push(work.image_count + ' 张图');
  if (work.video_count > 0) parts.push(work.video_count + ' 个视频');
  if (work.motion_count > 0) parts.push(work.motion_count + ' 个实况');
  return parts.join(' · ');
}

export function mediaDimensions(media: LibraryMedia) {
  return media.width && media.height ? media.width + '×' + media.height : '';
}

export function fileName(path: string) {
  return path.split(/[\\/]/).at(-1) || path;
}

export function formatBytesValue(bytes?: number | null) {
  if (bytes == null || bytes < 0) return '—';
  if (bytes < 1024) return bytes + ' B';
  if (bytes < 1024 * 1024) return (bytes / 1024).toFixed(1) + ' KB';
  if (bytes < 1024 * 1024 * 1024) return (bytes / 1024 / 1024).toFixed(1) + ' MB';
  if (bytes < 1024 * 1024 * 1024 * 1024) return (bytes / 1024 / 1024 / 1024).toFixed(2) + ' GB';
  return (bytes / 1024 / 1024 / 1024 / 1024).toFixed(2) + ' TB';
}

export function formatCount(value?: number | null) {
  return new Intl.NumberFormat('zh-CN').format(value || 0);
}

export function formatDay(value?: number | null) {
  if (!value) return '—';
  return new Date(value).toLocaleDateString('zh-CN', {
    year: 'numeric',
    month: '2-digit',
    day: '2-digit',
  });
}

export function formatDateTime(value?: number | null) {
  if (!value) return '—';
  return new Date(value).toLocaleString('zh-CN', { hour12: false });
}

export function platformLabel(platform: Platform) {
  return platformLabels[platform] || platformLabels[Platform.Unknown];
}

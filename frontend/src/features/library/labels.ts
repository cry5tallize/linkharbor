import {
  LibraryMediaFilter,
  LibrarySortOrder,
  LibraryAuthorSort,
  MediaKind,
  Platform,
  type LibraryItem,
} from '@/shared/contracts';
import { platformLabels } from '@/shared/contracts/labels';

export const mediaFilterLabels: Record<LibraryMediaFilter, string> = {
  [LibraryMediaFilter.FilterAll]: '全部',
  [LibraryMediaFilter.FilterImages]: '图片',
  [LibraryMediaFilter.FilterVideos]: '视频',
  [LibraryMediaFilter.FilterMotions]: '实况',
  [LibraryMediaFilter.FilterDocuments]: '文档',
};

export const fileSortLabels: Record<LibrarySortOrder, string> = {
  [LibrarySortOrder.SortRecent]: '最近下载',
  [LibrarySortOrder.SortOldest]: '最早下载',
  [LibrarySortOrder.SortLargest]: '文件最大',
};

export const authorSortLabels: Record<LibraryAuthorSort, string> = {
  [LibraryAuthorSort.AuthorRecent]: '最近下载',
  [LibraryAuthorSort.AuthorFiles]: '文件最多',
};

export const libraryPlatformOptions = [
  { value: Platform.Unknown, label: '全部平台' },
  { value: Platform.XHS, label: platformLabels[Platform.XHS] },
  { value: Platform.Kuaishou, label: platformLabels[Platform.Kuaishou] },
];

export function isImage(item: LibraryItem) {
  return item.kind === MediaKind.MediaImage;
}

export function isMotion(item: LibraryItem) {
  return item.kind === MediaKind.MediaMotion;
}

export function isVideo(item: LibraryItem) {
  return item.kind === MediaKind.MediaVideo;
}

export function isDocument(item: LibraryItem) {
  return item.kind >= MediaKind.MediaPretty;
}

export function fileKindLabel(kind: MediaKind): string {
  switch (kind) {
    case MediaKind.MediaImage:
      return '图片';
    case MediaKind.MediaVideo:
      return '视频';
    case MediaKind.MediaMotion:
      return '实况';
    case MediaKind.MediaText:
      return '笔记文本';
    case MediaKind.MediaPretty:
      return '笔记 JSON';
    case MediaKind.MediaRaw:
      return '原始响应';
    case MediaKind.MediaManifest:
      return '结果清单';
    default:
      return '文件';
  }
}

export function fileName(path: string) {
  return path.split(/[\\/]/).at(-1) || path;
}

export function fileExtension(path: string) {
  const name = fileName(path);
  const index = name.lastIndexOf('.');
  return index > 0 ? name.slice(index + 1).toUpperCase() : '';
}

/** A stable display ratio; download plans may be missing dimensions. */
export function mediaRatio(item: LibraryItem) {
  if (isDocument(item)) return 1.4;
  if (!item.width || !item.height) return 0.75;
  return Math.min(1.9, Math.max(0.55, item.width / item.height));
}

export function mediaDimensions(item: LibraryItem) {
  return item.width && item.height ? item.width + '×' + item.height : '';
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

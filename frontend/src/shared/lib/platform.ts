import { Platform } from '@/shared/contracts';

const xhsID = /^[a-f\d]{24}$/i;
const kuaishouID = /^[A-Za-z0-9_-]{6,128}$/;
const xhsHosts = ['xiaohongshu.com', 'xhslink.com', 'xhslink.cn'];
const kuaishouHosts = ['kuaishou.com', 'chenzhongtech.com'];

export function hostMatches(host: string, domains: readonly string[]): boolean {
  const normalized = host.toLowerCase();
  return domains.some((domain) => normalized === domain || normalized.endsWith('.' + domain));
}

export function isPlatformID(value: string): boolean {
  return xhsID.test(value) || kuaishouID.test(value);
}

function parseURL(value: string): URL | undefined {
  try {
    const url = new URL(value);
    if (!['http:', 'https:'].includes(url.protocol) || url.username || url.password) return;
    return url;
  } catch {
    return;
  }
}

export function detectPlatform(input: string): Platform {
  const value = input.trim();
  if (xhsID.test(value)) return Platform.XHS;
  if (kuaishouID.test(value)) return Platform.Kuaishou;
  const url = parseURL(value);
  if (!url) return Platform.Unknown;
  if (
    ['www.douyin.com', 'douyin.com', 'v.douyin.com'].includes(url.hostname) &&
    url.protocol === 'https:' &&
    !url.port
  )
    return Platform.Douyin;
  if (hostMatches(url.hostname, xhsHosts)) return Platform.XHS;
  if (hostMatches(url.hostname, kuaishouHosts)) return Platform.Kuaishou;
  return Platform.Unknown;
}

export function authorID(input: string): string {
  const value = input.trim();
  if (isPlatformID(value)) return value;
  const url = parseURL(value);
  if (!url) return '';
  if (
    detectPlatform(value) === Platform.Douyin &&
    url.hostname !== 'v.douyin.com' &&
    !url.searchParams.has('modal_id')
  )
    return url.pathname.match(/^\/user\/(MS4w[A-Za-z0-9_-]{2,124})\/?$/)?.[1] ?? '';
  if (hostMatches(url.hostname, ['xiaohongshu.com'])) {
    return url.pathname.match(/^\/user\/profile\/([a-f\d]{24})\/?$/i)?.[1] ?? '';
  }
  if (hostMatches(url.hostname, ['kuaishou.com'])) {
    return url.pathname.match(/^\/(?:profile|u)\/([A-Za-z0-9_-]{8,128})\/?$/)?.[1] ?? '';
  }
  return '';
}

export function authorProfileURL(platform: Platform, id: string): string {
  if (platform === Platform.Douyin && /^MS4w[A-Za-z0-9_-]{2,124}$/.test(id))
    return 'https://www.douyin.com/user/' + id;
  if (platform === Platform.XHS && xhsID.test(id))
    return 'https://www.xiaohongshu.com/user/profile/' + id;
  if (platform === Platform.Kuaishou && kuaishouID.test(id))
    return 'https://www.kuaishou.com/profile/' + id;
  return '';
}

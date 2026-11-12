import { CollectionMode, Platform } from '@/shared/contracts';
import { detectPlatform, hostMatches } from '@/shared/lib/platform';

const XHS_ID = /^[a-f\d]{24}$/i;
const KUAISHOU_ID = /^[A-Za-z0-9_-]{6,}$/;
const KUAISHOU_SEGMENT = /^[A-Za-z0-9_-]{8,}$/;

function pathOf(value: string): { host: string; path: string } | null {
  try {
    const url = new URL(value);
    return { host: url.hostname.toLowerCase(), path: url.pathname };
  } catch {
    return null;
  }
}

export function inspectInput(text: string, mode: CollectionMode) {
  const lines = text
    .split(/\r?\n/)
    .map((line) => line.trim())
    .filter(Boolean);
  const urls = text.match(/https?:\/\/[^\s<>“”「」()（）]+/g) || [];
  const ids = lines.filter((line) => XHS_ID.test(line) || KUAISHOU_ID.test(line));
  const values = urls.length
    ? [...urls.map((url) => url.replace(/[，。；;!！,.]+$/, '')), ...ids]
    : lines;
  let profiles = 0,
    notes = 0,
    invalid = 0,
    xhs = 0,
    kuaishou = 0,
    douyin = 0,
    shortLinks = 0;
  for (const value of values) {
    const platform = detectPlatform(value);
    if (platform === Platform.Unknown) {
      invalid++;
      continue;
    }
    if (platform === Platform.Douyin) {
      douyin++;
      const url = new URL(value);
      if (url.hostname === 'v.douyin.com' && url.pathname.replace(/\//g, '')) {
        shortLinks++;
        notes++;
      } else if (
        /^\/(video|note|slides)\/[0-9]{6,32}\/?$/.test(url.pathname) ||
        (/^[0-9]{6,32}$/.test(url.searchParams.get('modal_id') || '') &&
          (url.pathname === '/' || /^\/user\/MS4w[A-Za-z0-9_-]{2,124}\/?$/.test(url.pathname)))
      )
        notes++;
      else if (/^\/user\/MS4w[A-Za-z0-9_-]{2,124}\/?$/.test(url.pathname)) profiles++;
      else invalid++;
      continue;
    }
    if (platform === Platform.Kuaishou) {
      kuaishou++;
      if (KUAISHOU_ID.test(value)) {
        notes++;
        continue;
      }
      // A share link has no work id yet; the backend expands it before resolving.
      const location = pathOf(value);
      if (!location) {
        invalid++;
        continue;
      }
      const { host, path } = location;
      const segments = path.split('/').filter(Boolean);
      if (host.startsWith('v.') || path.startsWith('/f/')) {
        // A share link is expanded by the backend before it is resolved.
        shortLinks++;
        notes++;
      } else if (/^\/short-video\/[A-Za-z0-9_-]+$/.test(path)) notes++;
      else if (/^\/fw\/photo\/[A-Za-z0-9_-]+$/.test(path)) notes++;
      else if (
        segments.length === 3 &&
        (segments[0] === 'u' || segments[0] === 'profile') &&
        KUAISHOU_SEGMENT.test(segments[2])
      )
        notes++;
      // /profile/<eid> is the web profile; /u/<eid> is the live site's author page.
      else if (
        segments.length === 2 &&
        (segments[0] === 'u' || segments[0] === 'profile') &&
        KUAISHOU_SEGMENT.test(segments[1])
      )
        profiles++;
      else invalid++;
      continue;
    }
    xhs++;
    try {
      const url = new URL(value);
      if (
        url.username ||
        url.password ||
        !['http:', 'https:'].includes(url.protocol) ||
        !hostMatches(url.hostname.toLowerCase(), ['xiaohongshu.com', 'xhslink.com', 'xhslink.cn'])
      ) {
        invalid++;
        continue;
      }
      if (/^\/user\/profile\/[a-f\d]{24}\/[a-f\d]{24}\/?$/i.test(url.pathname)) notes++;
      else if (/^\/user\/profile\/[a-f\d]{24}\/?$/i.test(url.pathname)) profiles++;
      else if (url.pathname.startsWith('/user/profile/')) invalid++;
      else if (url.pathname.includes('/explore/') || url.pathname.includes('/discovery/item/'))
        notes++;
    } catch {
      if (!XHS_ID.test(value)) invalid++;
    }
  }
  const mismatch =
    (profiles > 0 && mode === CollectionMode.ModeNotes) ||
    (notes > 0 && mode === CollectionMode.ModeUsers);
  // A mixed batch would need two account pools; the backend assigns one account
  // per source, so a mixed platform batch is still fine, but the account picker
  // cannot narrow to one platform.
  const present = [
    [Platform.XHS, xhs],
    [Platform.Kuaishou, kuaishou],
    [Platform.Douyin, douyin],
  ].filter(([, count]) => count > 0);
  const platform = present.length === 1 ? present[0][0] : Platform.Unknown;
  return {
    values,
    count: values.length,
    // The caller picks the job mode from these two counts: a batch of author
    // pages is an author job, anything else parses works.
    profiles,
    notes,
    invalid,
    mismatch,
    mixed: profiles > 0 && notes > 0,
    shortLinks,
    platform,
    tooMany: values.length > 1000,
    canonical: values.join('\n'),
  };
}

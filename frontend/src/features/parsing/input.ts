import { CollectionMode, Platform } from '@/shared/contracts';

const XHS_ID = /^[a-f\d]{24}$/i;
const KUAISHOU_ID = /^[A-Za-z0-9_-]{6,}$/;
const KUAISHOU_SEGMENT = /^[A-Za-z0-9_-]{8,}$/;

function matchesHost(host: string, domains: string[]) {
  return domains.some((domain) => host === domain || host.endsWith('.' + domain));
}

function pathOf(value: string): { host: string; path: string } | null {
  try {
    const url = new URL(value);
    return { host: url.hostname.toLowerCase(), path: url.pathname };
  } catch {
    return null;
  }
}

/** Mirrors internal/modules/site.Detect, so the UI fails where the backend does. */
export function detectPlatform(value: string): Platform {
  if (XHS_ID.test(value)) return Platform.XHS;
  if (KUAISHOU_ID.test(value)) return Platform.Kuaishou;
  try {
    const url = new URL(value);
    const host = url.hostname.toLowerCase();
    if (matchesHost(host, ['xiaohongshu.com', 'xhslink.com', 'xhslink.cn'])) return Platform.XHS;
    if (matchesHost(host, ['kuaishou.com', 'chenzhongtech.com'])) return Platform.Kuaishou;
  } catch {
    // Not a URL and not an ID shape.
  }
  return Platform.Unknown;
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
    shortLinks = 0;
  for (const value of values) {
    const platform = detectPlatform(value);
    if (platform === Platform.Unknown) {
      invalid++;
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
        !matchesHost(url.hostname.toLowerCase(), ['xiaohongshu.com', 'xhslink.com', 'xhslink.cn'])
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
  const platform =
    xhs > 0 && kuaishou === 0
      ? Platform.XHS
      : kuaishou > 0 && xhs === 0
        ? Platform.Kuaishou
        : Platform.Unknown;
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

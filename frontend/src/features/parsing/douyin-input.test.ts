import { describe, expect, it } from 'vitest';
import { CollectionMode, Platform } from '@/shared/contracts';
import { authorID, authorProfileURL, detectPlatform } from '@/shared/lib/platform';
import { isUserID, userSpaceTarget } from '@/shared/navigation/user-space-target';
import { inspectInput } from './input';

describe('Douyin input and navigation', () => {
  it('keeps explicit links and legacy bare IDs separate', () => {
    const link = 'https://www.douyin.com/note/7433523124836060411/';
    expect(detectPlatform(link)).toBe(Platform.Douyin);
    expect(detectPlatform('7433523124836060411')).toBe(Platform.Kuaishou);
    expect(inspectInput(link, CollectionMode.ModeNotes)).toMatchObject({
      platform: Platform.Douyin,
      notes: 1,
      invalid: 0,
    });
    expect(
      inspectInput('分享 https://v.douyin.com/abc/。', CollectionMode.ModeNotes),
    ).toMatchObject({ platform: Platform.Douyin, shortLinks: 1, invalid: 0 });
    expect(
      inspectInput(
        'https://www.douyin.com.evil.test/note/7433523124836060411',
        CollectionMode.ModeNotes,
      ).invalid,
    ).toBe(1);
    expect(
      inspectInput(
        link + '\nhttps://www.kuaishou.com/short-video/3xgqbnzwbmekmqm',
        CollectionMode.ModeNotes,
      ).platform,
    ).toBe(Platform.Unknown);
  });
  it('carries the author platform through navigation', () => {
    const id = 'MS4wLjABAAAA_OFFLINE';
    const url = authorProfileURL(Platform.Douyin, id);
    expect(authorID(url + '/?from=share#tab')).toBe(id);
    expect(authorID(url + '?modal_id=7433523124836060411')).toBe('');
    expect(isUserID(url)).toBe(true);
    const target = userSpaceTarget(id, 'dy-account', Platform.Douyin);
    expect(new URLSearchParams(target.split('?')[1]).get('user')).toBe(url);
    expect(inspectInput(url, CollectionMode.ModeUsers)).toMatchObject({
      profiles: 1,
      notes: 0,
      invalid: 0,
      platform: Platform.Douyin,
    });
  });
});

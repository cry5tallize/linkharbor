import { describe, expect, it } from 'vitest';
import { Platform } from '@/shared/contracts';
import { authorID, authorProfileURL, detectPlatform, isPlatformID } from './platform';

describe('platform links', () => {
  it('recognizes platform IDs, full links and short links', () => {
    expect(detectPlatform('aaaaaaaaaaaaaaaaaaaaaaaa')).toBe(Platform.XHS);
    expect(detectPlatform('3xgqbnzwbmekmqm')).toBe(Platform.Kuaishou);
    expect(detectPlatform('https://xhslink.com/a/test')).toBe(Platform.XHS);
    expect(detectPlatform('https://v.kuaishou.com/AbCdEf')).toBe(Platform.Kuaishou);
    expect(detectPlatform('https://v.chenzhongtech.com/AbCdEf')).toBe(Platform.Kuaishou);
    expect(isPlatformID('未知作者')).toBe(false);
    expect(isPlatformID('a'.repeat(129))).toBe(false);
  });

  it('extracts author IDs without carrying access tokens into navigation', () => {
    expect(
      authorID(
        'https://www.xiaohongshu.com/user/profile/aaaaaaaaaaaaaaaaaaaaaaaa?xsec_token=private',
      ),
    ).toBe('aaaaaaaaaaaaaaaaaaaaaaaa');
    expect(authorID('https://live.kuaishou.com/u/3xgqbnzwbmekmqm')).toBe('3xgqbnzwbmekmqm');
    expect(authorID('https://www.kuaishou.com/profile/3xgqbnzwbmekmqm')).toBe('3xgqbnzwbmekmqm');
    expect(authorID('https://www.kuaishou.com/short-video/3x5sis96ki85stk')).toBe('');
  });

  it('rejects lookalike hosts, credentials and unsupported protocols', () => {
    for (const value of [
      'https://kuaishou.com.evil.example/profile/3xgqbnzwbmekmqm',
      'https://fakekuaishou.com/profile/3xgqbnzwbmekmqm',
      'https://user@www.kuaishou.com/profile/3xgqbnzwbmekmqm',
      'ftp://www.kuaishou.com/profile/3xgqbnzwbmekmqm',
    ]) {
      expect(detectPlatform(value)).toBe(Platform.Unknown);
      expect(authorID(value)).toBe('');
    }
  });

  it('builds author links only for valid supported identities', () => {
    expect(authorProfileURL(Platform.XHS, 'aaaaaaaaaaaaaaaaaaaaaaaa')).toBe(
      'https://www.xiaohongshu.com/user/profile/aaaaaaaaaaaaaaaaaaaaaaaa',
    );
    expect(authorProfileURL(Platform.Kuaishou, '3xgqbnzwbmekmqm')).toBe(
      'https://www.kuaishou.com/profile/3xgqbnzwbmekmqm',
    );
    expect(authorProfileURL(Platform.Unknown, '3xgqbnzwbmekmqm')).toBe('');
    expect(authorProfileURL(Platform.XHS, '../invalid')).toBe('');
  });
});

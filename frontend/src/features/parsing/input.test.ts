import { describe, expect, it } from 'vitest';
import { CollectionMode, Platform } from '@/shared/contracts';
import { inspectInput } from './input';

describe('shared input inspection', () => {
  it('recognizes liked-note links below a user profile without changing modes', () => {
    const link =
      'https://www.xiaohongshu.com/user/profile/6ac0ea510000000013030c02/6ac23ae3000000000a02226b?xsec_token=test%2Btoken%3D&xsec_source=pc_user';
    expect(inspectInput(link, CollectionMode.ModeNotes)).toMatchObject({
      count: 1,
      invalid: 0,
      mismatch: false,
      mixed: false,
      canonical: link,
    });
    expect(inspectInput(link, CollectionMode.ModeUsers).mismatch).toBe(true);
    expect(
      inspectInput(
        'https://www.xiaohongshu.com/user/profile/6ac0ea510000000013030c02/not-a-note',
        CollectionMode.ModeNotes,
      ).invalid,
    ).toBe(1);
  });
  it('extracts links from shared text and preserves signing parameters', () => {
    const input = inspectInput(
      '分享标题\nhttps://www.xiaohongshu.com/explore/aaaaaaaaaaaaaaaaaaaaaaaa?xsec_token=a%2Bb&xsec_source=pc_user。\n复制打开',
      CollectionMode.ModeNotes,
    );
    expect(input.canonical).toBe(
      'https://www.xiaohongshu.com/explore/aaaaaaaaaaaaaaaaaaaaaaaa?xsec_token=a%2Bb&xsec_source=pc_user',
    );
    expect(input.invalid).toBe(0);
  });
  it('reports mixed profiles and notes before submitting', () => {
    const input = inspectInput(
      'https://www.xiaohongshu.com/user/profile/bbbbbbbbbbbbbbbbbbbbbbbb\nhttps://www.xiaohongshu.com/explore/aaaaaaaaaaaaaaaaaaaaaaaa',
      CollectionMode.ModeNotes,
    );
    expect(input.mixed).toBe(true);
    expect(input.mismatch).toBe(true);
  });
  it('rejects foreign and credential-bearing URLs while allowing supported short links', () => {
    expect(inspectInput('https://evil.example/explore/123', CollectionMode.ModeNotes).invalid).toBe(
      1,
    );
    expect(
      inspectInput('https://password@www.xiaohongshu.com/explore/123', CollectionMode.ModeNotes)
        .invalid,
    ).toBe(1);
    expect(inspectInput('https://xhslink.com/a/test', CollectionMode.ModeNotes).invalid).toBe(0);
  });
  it('accepts Kuaishou work links and IDs', () => {
    for (const link of [
      'https://www.kuaishou.com/short-video/3x5sis96ki85stk',
      'https://www.kuaishou.com/fw/photo/3x5sis96ki85stk',
      'https://live.kuaishou.com/u/3xgqbnzwbmekmqm/3x5sis96ki85stk',
      '3x5sis96ki85stk',
    ]) {
      expect(inspectInput(link, CollectionMode.ModeNotes)).toMatchObject({
        count: 1,
        invalid: 0,
        notes: 1,
        platform: Platform.Kuaishou,
      });
    }
  });
  it('counts a Kuaishou share link as a work the backend will expand', () => {
    const short = inspectInput('https://v.kuaishou.com/AbCdEf', CollectionMode.ModeNotes);
    expect(short.shortLinks).toBe(1);
    expect(short.notes).toBe(1);
    expect(short.invalid).toBe(0);
  });
  it('counts Kuaishou author pages as author sources', () => {
    for (const link of [
      'https://www.kuaishou.com/profile/3xgqbnzwbmekmqm',
      // The live site serves the same author under both paths.
      'https://live.kuaishou.com/profile/3xgqbnzwbmekmqm',
      'https://live.kuaishou.com/u/3xgqbnzwbmekmqm',
    ]) {
      const input = inspectInput(link, CollectionMode.ModeUsers);
      expect(input).toMatchObject({ profiles: 1, notes: 0, invalid: 0 });
      // The same link in a work job is a mode mismatch, not a work.
      expect(inspectInput(link, CollectionMode.ModeNotes).mismatch).toBe(true);
    }
    expect(
      inspectInput('https://live.kuaishou.com/u/3xgqbnzwbmekmqm', CollectionMode.ModeUsers)
        .platform,
    ).toBe(Platform.Kuaishou);
  });
  it('reads the live-site work link with the creator in the path', () => {
    const input = inspectInput(
      'https://live.kuaishou.com/u/3xgqbnzwbmekmqm/3x5sis96ki85stk',
      CollectionMode.ModeNotes,
    );
    expect(input).toMatchObject({
      count: 1,
      notes: 1,
      profiles: 0,
      invalid: 0,
      platform: Platform.Kuaishou,
    });
  });
  it('reports a mixed-platform batch as unknown platform', () => {
    const input = inspectInput(
      'https://www.xiaohongshu.com/explore/aaaaaaaaaaaaaaaaaaaaaaaa\nhttps://www.kuaishou.com/short-video/3x5sis96ki85stk',
      CollectionMode.ModeNotes,
    );
    expect(input.invalid).toBe(0);
    expect(input.platform).toBe(Platform.Unknown);
    expect(
      inspectInput('https://www.kuaishou.com/short-video/3x5sis96ki85stk', CollectionMode.ModeNotes)
        .platform,
    ).toBe(Platform.Kuaishou);
  });
});

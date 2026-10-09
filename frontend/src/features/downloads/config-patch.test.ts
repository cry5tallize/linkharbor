import { expect, it } from 'vitest';
import { fixtureDownloadConfig } from '@/test/fixtures';
import { applyConfigPatch, configPatch } from './config-patch';
it('keeps per-note codec while inheriting changed directory and image defaults', () => {
  const base = fixtureDownloadConfig();
  const note = structuredClone(base);
  note.selection.video.codec_groups = ['h265'];
  const patch = configPatch(base, note);
  const changed = structuredClone(base);
  changed.output.directory = 'D:\\new';
  changed.media.images = false;
  const result = applyConfigPatch(changed, patch);
  expect(result.selection.video.codec_groups).toEqual(['h265']);
  expect(result.output.directory).toBe('D:\\new');
  expect(result.media.images).toBe(false);
  expect(applyConfigPatch(changed)).toEqual(changed);
});

import type { DownloadConfig } from '@/shared/contracts';
export type ConfigPatch = Record<string, unknown>;
function object(value: unknown): value is Record<string, unknown> {
  return !!value && typeof value === 'object' && !Array.isArray(value);
}
export function configPatch(base: DownloadConfig, next: DownloadConfig): ConfigPatch {
  const diff = (a: Record<string, unknown>, b: Record<string, unknown>): ConfigPatch =>
    Object.fromEntries(
      Object.entries(b).flatMap(([key, value]) => {
        if (JSON.stringify(a[key]) === JSON.stringify(value)) return [];
        return [
          [key, object(value) && object(a[key]) ? diff(a[key], value) : structuredClone(value)],
        ];
      }),
    );
  return diff(base as unknown as ConfigPatch, next as unknown as ConfigPatch);
}
export function applyConfigPatch(base: DownloadConfig, patch?: ConfigPatch): DownloadConfig {
  const merge = (a: ConfigPatch, b: ConfigPatch): ConfigPatch =>
    Object.fromEntries(
      [...new Set([...Object.keys(a), ...Object.keys(b)])].map((key) => [
        key,
        key in b
          ? object(a[key]) && object(b[key])
            ? merge(a[key], b[key])
            : structuredClone(b[key])
          : structuredClone(a[key]),
      ]),
    );
  return merge(base as unknown as ConfigPatch, patch || {}) as unknown as DownloadConfig;
}

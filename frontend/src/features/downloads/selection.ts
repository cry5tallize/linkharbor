import {
  HDRMode,
  ImageMode,
  LiveMode,
  VideoMode,
  type DownloadConfig,
  type MediaCandidate,
  type PlanPreview,
  MediaKind,
} from '@/shared/contracts';

export function automaticVideo(): DownloadConfig['selection']['video'] {
  return {
    mode: VideoMode.VideoBest,
    candidate_ids: [],
    codec_groups: [],
    containers: [],
    min_long_edge: 0,
    max_long_edge: 0,
    max_short_edge: 0,
    width: 0,
    height: 0,
    min_fps: 0,
    max_fps: 0,
    hdr: HDRMode.HDRAny,
    allow_unknown: true,
  };
}
export function initialDownloadConfig(
  defaults: DownloadConfig,
  supplied?: DownloadConfig,
  force = false,
) {
  const next = structuredClone(supplied || defaults);
  next.selection.video = { ...automaticVideo(), ...next.selection.video };
  next.selection.images.mode ||= ImageMode.ImageBest;
  next.selection.live_photo ||= LiveMode.LiveBoth;
  if (!supplied) {
    next.media.pretty = false;
    next.selection.motion = automaticVideo();
    next.media.live_photo_static = true;
  }
  if (force) next.dedup.force = true;
  return next;
}
export function changeVideo(
  config: DownloadConfig,
  patch: Partial<DownloadConfig['selection']['video']>,
) {
  return {
    ...config,
    selection: {
      ...config.selection,
      motion: config.selection.motion || automaticVideo(),
      video: { ...config.selection.video, ...patch },
    },
  };
}
export function changeLive(config: DownloadConfig, value: LiveMode) {
  return {
    ...config,
    media: {
      ...config.media,
      live_photo_static: value === LiveMode.LiveBoth || value === LiveMode.LiveStatic,
      live_photo_motion: value === LiveMode.LiveBoth || value === LiveMode.LiveMotion,
    },
    selection: {
      ...config.selection,
      live_photo: value,
      motion: config.selection.motion || automaticVideo(),
    },
  };
}
export function candidateCodec(candidate: MediaCandidate) {
  return candidate.representation.codec || candidate.representation.codec_group || '';
}
export function codecLabel(codec: string) {
  return (
    ({ h264: 'H.264', h265: 'H.265 / HEVC', av1: 'AV1', vp9: 'VP9' } as Record<string, string>)[
      codec.toLowerCase()
    ] || codec
  );
}
export function resolutionLabel(width: number, height: number) {
  const edge = Math.min(width, height);
  return (
    ([360, 480, 720, 1080, 1440, 2160].includes(edge) ? edge + 'p · ' : '') + width + ' × ' + height
  );
}
export function isContentFile(file: NonNullable<PlanPreview['files']>[number]) {
  return file.kind !== MediaKind.MediaManifest;
}

export function advancedSelectionLabels(config: DownloadConfig): string[] {
  const labels: string[] = [];
  const describeVideo = (
    video: DownloadConfig['selection']['video'],
    prefix: string,
    motion = false,
  ) => {
    if (video.mode !== VideoMode.VideoBest && video.mode !== VideoMode.VideoDefault)
      labels.push(prefix + '版本策略');
    if (video.candidate_ids?.length) labels.push(prefix + '指定版本');
    if (video.codec_groups?.length) labels.push(prefix + '编码');
    if (video.containers?.length) labels.push(prefix + '容器');
    if (
      video.min_long_edge ||
      video.max_long_edge ||
      (motion && (video.width || video.height || video.max_short_edge))
    )
      labels.push(prefix + '尺寸');
    if (video.min_fps || video.max_fps) labels.push(prefix + '帧率');
    if (video.hdr !== HDRMode.HDRAny) labels.push(prefix + 'HDR');
    if (!video.allow_unknown) labels.push(prefix + '排除未知规格');
  };
  describeVideo(config.selection.video, '视频');
  if (config.selection.motion) describeVideo(config.selection.motion, '实况', true);
  const images = config.selection.images;
  if (images.mode !== ImageMode.ImageBest && images.mode !== ImageMode.ImageDefault)
    labels.push('图片版本策略');
  if (images.candidate_ids?.length) labels.push('图片指定版本');
  if (images.scenes?.length) labels.push('图片场景');
  if (images.formats?.length) labels.push('图片格式');
  if (images.first_index || images.last_index) labels.push('图片范围');
  if (images.excluded_indices?.length) labels.push('图片排除项');
  return labels;
}

export function clearAdvancedSelection(config: DownloadConfig): DownloadConfig {
  const video = config.selection.video;
  return {
    ...config,
    selection: {
      ...config.selection,
      video: {
        ...automaticVideo(),
        width: video.width,
        height: video.height,
        max_short_edge: video.max_short_edge,
      },
      motion: config.selection.motion ? automaticVideo() : config.selection.motion,
      images: {
        ...config.selection.images,
        mode: ImageMode.ImageBest,
        candidate_ids: [],
        scenes: [],
        formats: [],
        first_index: 0,
        last_index: 0,
        excluded_indices: [],
      },
    },
  };
}

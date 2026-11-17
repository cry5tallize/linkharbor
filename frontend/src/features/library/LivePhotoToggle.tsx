import { CameraOutlined, PlayCircleOutlined } from '@ant-design/icons';
import type { MediaSlide } from './media-slides';

export function LivePhotoToggle({
  slide,
  mediaID,
  onChange,
}: {
  slide: MediaSlide;
  mediaID: string;
  onChange: (id: string) => void;
}) {
  if (!slide.still || !slide.motion) return null;
  return (
    <div
      className="live-photo-toggle"
      role="group"
      aria-label="实况照片显示方式"
      data-interactive=""
    >
      <button
        type="button"
        aria-pressed={mediaID === slide.still.id}
        onClick={() => onChange(slide.still!.id)}
      >
        <CameraOutlined aria-hidden="true" />
        照片
      </button>
      <button
        type="button"
        aria-pressed={mediaID === slide.motion.id}
        onClick={() => onChange(slide.motion!.id)}
      >
        <PlayCircleOutlined aria-hidden="true" />
        实况
      </button>
    </div>
  );
}

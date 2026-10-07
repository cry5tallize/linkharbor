import { useEffect, useRef, useState } from 'react';
import { PlayCircleOutlined } from '@ant-design/icons';
import { NoteCover } from '@/shared/components/NoteCover';
import { downloadMediaURL } from './api';

export function LocalVideoCover({
  taskID,
  fileID,
  coverURL,
  title,
}: {
  taskID: string;
  fileID: string;
  coverURL: string;
  title: string;
}) {
  const element = useRef<HTMLDivElement>(null);
  const [visible, setVisible] = useState(false);
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    if (!element.current) return;
    if (!('IntersectionObserver' in window)) return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) {
          setVisible(true);
          observer.disconnect();
        }
      },
      { rootMargin: '100px' },
    );
    observer.observe(element.current);
    return () => observer.disconnect();
  }, []);
  return (
    <div ref={element} className="local-video-cover">
      {!visible || failed ? (
        <NoteCover src={coverURL} title={title} />
      ) : (
        <video
          src={downloadMediaURL(taskID, fileID)}
          poster={coverURL || undefined}
          preload="metadata"
          muted
          playsInline
          onLoadedMetadata={(event) => {
            if (event.currentTarget.duration > 0.1) event.currentTarget.currentTime = 0.1;
          }}
          onError={() => setFailed(true)}
        />
      )}
      <PlayCircleOutlined />
    </div>
  );
}

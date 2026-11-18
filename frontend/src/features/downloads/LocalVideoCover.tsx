import { PlayCircleOutlined } from '@ant-design/icons';
import { NoteCover } from '@/shared/components/NoteCover';
import { useCoverRevision } from '@/shared/cover-store';
import { downloadMediaURL } from './api';

export function LocalVideoCover({
  taskID,
  fileID,
  noteID,
  title,
}: {
  taskID: string;
  fileID: string;
  noteID: string;
  title: string;
}) {
  const revision = useCoverRevision(noteID);
  const thumbnail = downloadMediaURL(taskID, fileID, true);
  return (
    <div className="local-video-cover">
      <NoteCover src={`${thumbnail}&v=${encodeURIComponent(revision)}`} title={title} />
      <PlayCircleOutlined aria-hidden="true" />
    </div>
  );
}

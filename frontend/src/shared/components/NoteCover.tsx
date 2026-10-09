import { useState } from 'react';
import { FileImageOutlined } from '@ant-design/icons';
import { useCoverRevision } from '@/shared/cover-store';

export function NoteCover({
  src,
  title,
  noteID = '',
  version = '',
}: {
  src: string;
  title: string;
  noteID?: string;
  version?: string | number;
}) {
  const revision = useCoverRevision(noteID);
  const local = noteID
    ? '/note-cover/' +
      encodeURIComponent(noteID) +
      '?v=' +
      encodeURIComponent(version) +
      ':' +
      revision
    : '';
  const [failed, setFailed] = useState<{ local?: string; remote?: string }>({});
  const address = local && failed.local !== local ? local : src && failed.remote !== src ? src : '';
  return (
    <div className="note-cover">
      {address ? (
        <img
          src={address}
          alt={title || '笔记封面'}
          loading="lazy"
          referrerPolicy="no-referrer"
          onError={() =>
            setFailed((old) => ({ ...old, [address === local ? 'local' : 'remote']: address }))
          }
        />
      ) : (
        <div className="note-cover-placeholder">
          <FileImageOutlined />
          <span>暂无封面</span>
        </div>
      )}
    </div>
  );
}

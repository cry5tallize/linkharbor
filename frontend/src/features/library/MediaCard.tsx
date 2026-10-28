import { useState, type ReactNode } from 'react';
import { Button, Dropdown } from 'antd';
import { SafeTooltip as Tooltip } from '@/shared/components/SafeTooltip';
import {
  ExportOutlined,
  FileImageOutlined,
  FileOutlined,
  FolderOpenOutlined,
  MoreOutlined,
  PlayCircleFilled,
  UserOutlined,
} from '@ant-design/icons';
import type { LibraryItem } from '@/shared/contracts';
import { NoteCover } from '@/shared/components/NoteCover';
import { UserAvatar } from '@/shared/components/UserAvatar';
import { downloadMediaURL } from './api';
import {
  fileName,
  fileExtension,
  fileKindLabel,
  formatBytesValue,
  isDocument,
  isImage,
  isMotion,
  isVideo,
  mediaDimensions,
  mediaRatio,
} from './labels';

export type LibraryCardActions = {
  openFile: () => void;
  openFolder: () => void;
  openNote: () => void;
  openTask: () => void;
  openAuthor: () => void;
};

export function MediaCard({
  item,
  onOpen,
  actions,
}: {
  item: LibraryItem;
  onOpen: () => void;
  actions: LibraryCardActions;
}) {
  const title = item.title || fileName(item.relative_path) || '未命名文件';
  const dimensions = mediaDimensions(item);
  const fileLabel = title + ' · ' + fileName(item.relative_path);
  return (
    <article className="library-card">
      <div className="library-card-frame">
        <button
          type="button"
          className="library-card-preview"
          aria-label={'预览文件：' + fileLabel}
          title={[title, dimensions].filter(Boolean).join(' · ')}
          onClick={onOpen}
        >
          <span className="library-card-media" style={{ aspectRatio: String(mediaRatio(item)) }}>
            <CardMedia item={item} title={title} />
          </span>
        </button>
        <div className="library-card-actions">
          <Tooltip title="打开文件">
            <Button
              type="text"
              size="small"
              className="library-card-action"
              icon={<ExportOutlined />}
              aria-label={'系统打开：' + fileLabel}
              onClick={actions.openFile}
            />
          </Tooltip>
          <Tooltip title="打开所在文件夹">
            <Button
              type="text"
              size="small"
              className="library-card-action"
              icon={<FolderOpenOutlined />}
              aria-label={'打开所在文件夹：' + fileLabel}
              onClick={actions.openFolder}
            />
          </Tooltip>
          <Dropdown
            trigger={['click']}
            placement="bottomRight"
            menu={{
              items: [
                { key: 'note', label: '查看笔记内容' },
                { key: 'task', label: '查看下载任务' },
              ],
              onClick: ({ key }) => (key === 'note' ? actions.openNote() : actions.openTask()),
            }}
          >
            <Button
              type="text"
              size="small"
              className="library-card-action"
              icon={<MoreOutlined />}
              aria-label={'更多文件操作：' + fileLabel}
            />
          </Dropdown>
        </div>
        <span className="library-card-badge">{badgeLabel(item)}</span>
      </div>
      <div className="library-card-text">
        <button
          type="button"
          className="library-card-title"
          aria-label={'查看文件：' + fileLabel}
          title={title}
          onClick={onOpen}
        >
          {title}
        </button>
        <div className="library-card-byline">
          {item.author_id ? (
            <button
              type="button"
              className="library-card-author"
              aria-label={'查看本地作者：' + (item.author_name || '未知作者')}
              title={item.author_name || '未知作者'}
              onClick={actions.openAuthor}
            >
              <UserAvatar url={item.author_avatar} name={item.author_name || '作者'} size={16} />
              <span>{item.author_name || '未知作者'}</span>
            </button>
          ) : (
            <span className="library-card-author is-static">
              <UserOutlined aria-hidden="true" />
              <span>未知作者</span>
            </span>
          )}
          <span className="library-card-size" title={item.relative_path}>
            {formatBytesValue(item.bytes)}
          </span>
        </div>
      </div>
    </article>
  );
}

function badgeLabel(item: LibraryItem) {
  if (isImage(item) || isDocument(item)) return '';
  return isMotion(item) ? '实况' : '视频';
}

function CardMedia({ item, title }: { item: LibraryItem; title: string }) {
  const [loaded, setLoaded] = useState(false);
  const [failed, setFailed] = useState(false);
  if (isImage(item) && !failed) {
    return (
      <>
        <img
          className={'library-card-image' + (loaded ? ' is-loaded' : '')}
          src={downloadMediaURL(item.task_id, item.id, true)}
          alt={title}
          loading="lazy"
          decoding="async"
          draggable={false}
          onLoad={() => setLoaded(true)}
          onError={() => setFailed(true)}
        />
      </>
    );
  }
  if (isImage(item) && failed) {
    return <FileTile icon={<FileImageOutlined />} label="文件不可用" />;
  }
  if (isVideo(item) || isMotion(item)) {
    return (
      <>
        <NoteCover
          src={item.cover_url}
          title={title}
          noteID={item.note_id}
          version={item.snapshot_id}
        />
        <span className="library-card-play" aria-hidden="true">
          <PlayCircleFilled />
        </span>
      </>
    );
  }
  return (
    <FileTile
      icon={<FileOutlined />}
      label={fileKindLabel(item.kind)}
      extension={fileExtension(item.relative_path)}
    />
  );
}

function FileTile({
  icon,
  label,
  extension,
}: {
  icon: ReactNode;
  label: string;
  extension?: string;
}) {
  return (
    <span className="library-file-tile">
      <span className="library-file-tile-icon" aria-hidden="true">
        {icon}
      </span>
      <span className="library-file-tile-label">{label}</span>
      {extension && <span className="library-file-tile-extension">{extension}</span>}
    </span>
  );
}

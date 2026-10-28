import { useEffect, useState } from 'react';
import { Alert, App, Button, Tag } from 'antd';
import { SafeTooltip as Tooltip } from '@/shared/components/SafeTooltip';
import {
  CopyOutlined,
  ExportOutlined,
  FileTextOutlined,
  FolderOpenOutlined,
  LeftOutlined,
  LoadingOutlined,
  RightOutlined,
} from '@ant-design/icons';
import { useNavigate } from 'react-router';
import type { LibraryItem } from '@/shared/contracts';
import { AppModal } from '@/shared/components/AppModal';
import { UserAvatar } from '@/shared/components/UserAvatar';
import { copyText } from './clipboard';
import { downloadMediaURL, openDownloadFile, openDownloadDirectory } from './api';
import {
  fileKindLabel,
  fileName,
  formatBytesValue,
  formatDateTime,
  isDocument,
  isImage,
  isMotion,
  isVideo,
  mediaDimensions,
  platformLabel,
} from './labels';

export function LibraryViewer({
  items,
  index,
  onIndex,
  onClose,
  hasMore,
  loadingMore,
  onLoadMore,
  onOpenAuthor,
}: {
  items: LibraryItem[];
  index: number;
  onIndex: (index: number) => void;
  onClose: () => void;
  hasMore: boolean;
  loadingMore: boolean;
  onLoadMore: () => void;
  onOpenAuthor: (item: LibraryItem) => void;
}) {
  const item = items[index];
  const { message } = App.useApp();
  const navigate = useNavigate();
  useEffect(() => {
    if (index < 0 || index >= items.length) return;
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.altKey || event.metaKey || event.ctrlKey) return;
      const target = event.target;
      if (
        target instanceof Element &&
        target.closest('input, textarea, select, .ant-select, video')
      )
        return;
      if (event.key === 'ArrowLeft' && index > 0) {
        event.preventDefault();
        onIndex(index - 1);
      }
      if (event.key === 'ArrowRight' && index < items.length - 1) {
        event.preventDefault();
        onIndex(index + 1);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, [index, items.length, onIndex]);

  if (!item) return null;
  const title = item.title || fileName(item.relative_path) || '未命名文件';
  const open = async (action: () => Promise<void>, failure: string) => {
    try {
      await action();
    } catch (error) {
      void message.error((error as Error).message || failure);
    }
  };
  const copy = async () => {
    const copied = await copyText(item.absolute_path);
    if (copied) void message.success('已复制文件路径');
    else void message.error('当前环境无法复制文件路径');
  };
  return (
    <AppModal
      open
      title={null}
      footer={null}
      closable
      width="min(1180px, calc(100vw - 48px))"
      className="library-viewer-modal"
      onCancel={onClose}
      destroyOnHidden
      styles={{ body: { padding: 0, overflow: 'hidden' } }}
    >
      <div className="library-viewer">
        <div className="library-viewer-stage" aria-label={'文件预览：' + title}>
          <ViewerMedia
            key={item.id}
            item={item}
            onOpenFallback={() =>
              void open(() => openDownloadFile(item.task_id, item.id), '无法打开文件')
            }
          />
          <nav className="library-viewer-nav" aria-label="文件导航">
            <Tooltip title="上一个文件" placement="right">
              <button
                type="button"
                className="library-viewer-nav-button"
                aria-label="上一个文件"
                disabled={index <= 0}
                onClick={() => onIndex(index - 1)}
              >
                <LeftOutlined />
              </button>
            </Tooltip>
            <Tooltip title="下一个文件" placement="left">
              <button
                type="button"
                className="library-viewer-nav-button"
                aria-label="下一个文件"
                disabled={index >= items.length - 1}
                onClick={() => onIndex(index + 1)}
              >
                <RightOutlined />
              </button>
            </Tooltip>
          </nav>
          <div className="library-viewer-stage-foot">
            <span>
              {index + 1} / {items.length}
            </span>
            <span className="library-viewer-hint">← → 切换 · Esc 关闭</span>
          </div>
        </div>
        <aside className="library-viewer-info" aria-label="文件信息">
          <div className="library-viewer-heading">
            <div className="library-viewer-badges">
              <Tag variant="filled">{fileKindLabel(item.kind)}</Tag>
              <Tag variant="filled">{platformLabel(item.platform)}</Tag>
            </div>
            <h2 title={title}>{title}</h2>
          </div>
          {item.author_id && (
            <button
              type="button"
              className="library-viewer-author"
              aria-label={'查看本地作者：' + (item.author_name || '未知作者')}
              onClick={() => onOpenAuthor(item)}
            >
              <UserAvatar url={item.author_avatar} name={item.author_name || '作者'} size={30} />
              <span>
                <strong>{item.author_name || '未知作者'}</strong>
                <small>进入本地作者空间</small>
              </span>
            </button>
          )}
          <dl className="library-viewer-meta">
            <div>
              <dt>大小</dt>
              <dd>{formatBytesValue(item.bytes)}</dd>
            </div>
            {!!mediaDimensions(item) && (
              <div>
                <dt>尺寸</dt>
                <dd>{mediaDimensions(item)}</dd>
              </div>
            )}
            {!!item.format && (
              <div>
                <dt>格式</dt>
                <dd>{item.format.toUpperCase()}</dd>
              </div>
            )}
            <div>
              <dt>下载于</dt>
              <dd>{formatDateTime(item.downloaded_at_ms)}</dd>
            </div>
          </dl>
          <div className="library-viewer-path" title={item.absolute_path}>
            {item.absolute_path}
          </div>
          <div className="library-viewer-actions">
            <Button
              type="primary"
              icon={<ExportOutlined />}
              onClick={() =>
                void open(() => openDownloadFile(item.task_id, item.id), '无法打开文件')
              }
            >
              系统打开
            </Button>
            <Button
              icon={<FolderOpenOutlined />}
              onClick={() =>
                void open(() => openDownloadDirectory(item.task_id), '无法打开所在文件夹')
              }
            >
              文件夹
            </Button>
            <Tooltip title="复制文件路径">
              <Button
                type="text"
                icon={<CopyOutlined />}
                aria-label="复制文件路径"
                onClick={() => void copy()}
              />
            </Tooltip>
          </div>
          <div className="library-viewer-links">
            <Button
              type="link"
              size="small"
              icon={<FileTextOutlined />}
              onClick={() =>
                void navigate(
                  '/notes/' + item.note_id + '?snapshot=' + encodeURIComponent(item.snapshot_id),
                )
              }
            >
              查看笔记内容
            </Button>
            <Button
              type="link"
              size="small"
              onClick={() =>
                void navigate(
                  '/downloads?task=' +
                    encodeURIComponent(item.task_id) +
                    '&file=' +
                    encodeURIComponent(item.id),
                )
              }
            >
              查看下载任务
            </Button>
          </div>
          {hasMore && (
            <Button
              block
              loading={loadingMore}
              onClick={onLoadMore}
              className="library-viewer-more"
            >
              继续加载文件
            </Button>
          )}
        </aside>
      </div>
    </AppModal>
  );
}

function ViewerMedia({ item, onOpenFallback }: { item: LibraryItem; onOpenFallback: () => void }) {
  const [state, setState] = useState<'loading' | 'ready' | 'error'>('loading');
  const source = downloadMediaURL(item.task_id, item.id);
  if (isImage(item)) {
    return (
      <div className="library-viewer-canvas">
        {state === 'loading' && (
          <span className="library-viewer-loading" role="status" aria-label="正在加载图片">
            <LoadingOutlined />
          </span>
        )}
        {state === 'error' ? (
          <Alert
            type="warning"
            showIcon
            title="文件不可用或图片格式不支持内置预览"
            action={<Button onClick={onOpenFallback}>系统打开</Button>}
          />
        ) : (
          <img
            className={'library-viewer-image' + (state === 'ready' ? ' is-ready' : '')}
            src={source}
            alt={item.title || fileName(item.relative_path)}
            draggable={false}
            onLoad={() => setState('ready')}
            onError={() => setState('error')}
          />
        )}
      </div>
    );
  }
  if (isVideo(item) || isMotion(item)) {
    return (
      <div className="library-viewer-canvas is-dark">
        {state === 'error' ? (
          <Alert
            type="warning"
            showIcon
            title="视频文件不可用或格式不支持内置播放"
            action={<Button onClick={onOpenFallback}>系统打开</Button>}
          />
        ) : (
          <video
            className="library-viewer-video"
            src={source}
            controls
            autoPlay
            playsInline
            preload="metadata"
            onLoadedMetadata={() => setState('ready')}
            onError={() => setState('error')}
          />
        )}
      </div>
    );
  }
  if (isDocument(item)) {
    return (
      <div className="library-viewer-canvas is-text">
        <TextFile key={item.id} item={item} />
      </div>
    );
  }
  return (
    <div className="library-viewer-canvas">
      <Alert
        type="info"
        showIcon
        title="该文件类型不支持内置预览"
        action={<Button onClick={onOpenFallback}>系统打开</Button>}
      />
    </div>
  );
}

function TextFile({ item }: { item: LibraryItem }) {
  const [state, setState] = useState({ text: '', error: '' });
  useEffect(() => {
    const controller = new AbortController();
    void fetch(downloadMediaURL(item.task_id, item.id), { signal: controller.signal })
      .then(async (response) => {
        if (!response.ok) throw new Error('文件不可用');
        return readCappedText(response);
      })
      .then((text) => setState({ text, error: '' }))
      .catch((error: Error) => {
        if (!controller.signal.aborted) setState({ text: '', error: error.message || '读取失败' });
      });
    return () => controller.abort();
  }, [item.task_id, item.id]);
  if (state.error) {
    return <Alert type="warning" showIcon title="无法读取文件内容" description={state.error} />;
  }
  return (
    <pre className="library-viewer-text" aria-label="文本文件内容">
      {state.text || '正在读取…'}
    </pre>
  );
}

async function readCappedText(response: Response) {
  const limit = 256 * 1024;
  if (!response.body) return response.text();
  const reader = response.body.getReader();
  const decoder = new TextDecoder();
  let text = '';
  let bytes = 0;
  try {
    while (bytes < limit) {
      const chunk = await reader.read();
      if (chunk.done) break;
      bytes += chunk.value.length;
      text += decoder.decode(chunk.value, { stream: true });
    }
    text += decoder.decode();
    if (bytes >= limit) text += '\n\n… 文件较大，仅显示前 256 KB';
    return text;
  } finally {
    void reader.cancel().catch(() => undefined);
  }
}

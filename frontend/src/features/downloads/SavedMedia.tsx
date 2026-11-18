import { memo, useEffect, useState } from 'react';
import { Alert, App, Button, Image, Input } from 'antd';
import { SafeTooltip as Tooltip } from '@/shared/components/SafeTooltip';
import {
  LeftOutlined,
  RightOutlined,
  PlayCircleOutlined,
  ExportOutlined,
  FileTextOutlined,
  SearchOutlined,
} from '@ant-design/icons';
import { ItemState, MediaKind, type DownloadTask, type DownloadItem } from '@/shared/contracts';
import { formatBytes } from '@/features/notes/labels';
import { downloadMediaURL, openDownloadFile } from './api';
import { mediaLabels } from './labels';
import { usePageFilters } from '@/shared/hooks/use-page-filters';
import { VideoPlayer } from '@/shared/components/media/VideoPlayer';

export const SavedMedia = memo(function SavedMedia({
  task,
  items,
  initialFileID,
}: {
  task: DownloadTask;
  items: DownloadItem[];
  initialFileID?: string;
}) {
  const { message } = App.useApp();
  const { update } = usePageFilters();
  const files = items.filter(
    (item) =>
      [ItemState.ItemSucceeded, ItemState.ItemSkipped].includes(item.state) &&
      item.result.relative_path,
  );
  const media = files.filter((item) =>
    [
      MediaKind.MediaImage,
      MediaKind.MediaVideo,
      MediaKind.MediaMotion,
      MediaKind.MediaText,
    ].includes(item.kind),
  );
  const [selection, setSelection] = useState({ source: initialFileID, id: initialFileID || '' });
  const [errorID, setErrorID] = useState('');
  const [limit, setLimit] = useState(60);
  const [opening, setOpening] = useState(false);
  const [search, setSearch] = useState('');
  const selectedID = selection.source === initialFileID ? selection.id : initialFileID;
  const selected = media.find((item) => item.id === selectedID) || media[0];
  function selectFile(id: string) {
    setSelection({ source: initialFileID, id });
    update({ file: id });
  }
  if (!selected)
    return (
      <Alert
        type="info"
        title="暂无已保存的媒体内容"
        description={
          files.length ? '已保存的附加文件可在文件明细中查看。' : '下载完成后可在这里预览。'
        }
      />
    );
  const index = media.indexOf(selected);
  const url = downloadMediaURL(task.id, selected.id);
  const pair = task.live_pairs?.find(
    (pair) =>
      pair.static_keys?.includes(selected.asset_key) ||
      pair.motion_keys?.includes(selected.asset_key),
  );
  const motion = pair && media.find((item) => pair.motion_keys?.includes(item.asset_key));
  const still = pair && media.find((item) => pair.static_keys?.includes(item.asset_key));
  const open = async () => {
    setOpening(true);
    try {
      await openDownloadFile(task.id, selected.id);
    } catch (error) {
      void message.error((error as Error).message);
    } finally {
      setOpening(false);
    }
  };
  return (
    <section className="saved-media" aria-label="已保存内容预览">
      <div className="saved-media-layout">
        <div className="saved-media-main">
          <div
            className="saved-media-stage"
            onKeyDown={(event) => {
              if (event.target !== event.currentTarget) return;
              if (event.key === 'ArrowLeft' && index > 0) {
                event.preventDefault();
                selectFile(media[index - 1].id);
              }
              if (event.key === 'ArrowRight' && index < media.length - 1) {
                event.preventDefault();
                selectFile(media[index + 1].id);
              }
            }}
            tabIndex={0}
            aria-label="媒体预览"
          >
            {errorID === selected.id ? (
              <Alert
                type="warning"
                title="文件不可用或格式不支持内置预览"
                action={
                  <Button loading={opening} onClick={() => void open()}>
                    系统打开
                  </Button>
                }
              />
            ) : selected.kind === MediaKind.MediaImage ? (
              <Image
                key={selected.id}
                src={url}
                alt="已保存图片"
                onError={() => setErrorID(selected.id)}
              />
            ) : selected.kind === MediaKind.MediaText ? (
              <TextPreview key={selected.id} url={url} />
            ) : (
              <VideoPlayer
                key={selected.id}
                src={url}
                poster={downloadMediaURL(task.id, selected.id, true)}
                title={selected.result.relative_path.split(/[\\/]/).at(-1)}
                onOpenFallback={() => void open()}
                onNext={
                  index < media.length - 1 ? () => selectFile(media[index + 1].id) : undefined
                }
                nextLabel="下一个文件"
              />
            )}
          </div>
          <div className="saved-media-toolbar">
            <span>
              {mediaLabels[selected.kind]} {index + 1} / {media.length}
            </span>
            <span>
              {selected.representation.width && selected.representation.height
                ? selected.representation.width + '×' + selected.representation.height + ' · '
                : ''}
              {[
                selected.representation.codec_group || selected.representation.format,
                formatBytes(selected.result.bytes),
              ]
                .filter(Boolean)
                .join(' · ')}
            </span>
            <div>
              <Tooltip title="上一个">
                <Button
                  icon={<LeftOutlined />}
                  aria-label="上一个下载文件"
                  disabled={index === 0}
                  onClick={() => selectFile(media[index - 1].id)}
                />
              </Tooltip>
              <Tooltip title="下一个">
                <Button
                  icon={<RightOutlined />}
                  aria-label="下一个下载文件"
                  disabled={index === media.length - 1}
                  onClick={() => selectFile(media[index + 1].id)}
                />
              </Tooltip>
              <Button icon={<ExportOutlined />} loading={opening} onClick={() => void open()}>
                系统打开
              </Button>
            </div>
          </div>
          <div className="saved-media-file-caption">
            <span title={selected.result.relative_path}>
              {selected.result.relative_path.split(/[\\/]/).at(-1)}
            </span>
            {motion && selected.id !== motion.id && (
              <Button
                size="small"
                icon={<PlayCircleOutlined />}
                onClick={() => selectFile(motion.id)}
              >
                播放实况
              </Button>
            )}
            {still && selected.id !== still.id && (
              <Button size="small" onClick={() => selectFile(still.id)}>
                查看照片
              </Button>
            )}
          </div>
        </div>
        <aside className="saved-media-navigator" aria-label="预览文件导航">
          <div className="saved-media-navigator-heading">
            <strong>已保存内容</strong>
            <span>{media.length}</span>
          </div>
          {media.length > 8 && (
            <Input
              prefix={<SearchOutlined />}
              size="small"
              aria-label="搜索已保存文件"
              placeholder="搜索文件"
              allowClear
              value={search}
              onChange={(event) => {
                setSearch(event.target.value);
                setLimit(60);
              }}
            />
          )}
          <div className="saved-media-thumbnails">
            {media
              .filter(
                (item) =>
                  !search || item.result.relative_path.toLowerCase().includes(search.toLowerCase()),
              )
              .slice(0, limit)
              .map((item) => (
                <Tooltip
                  key={item.id}
                  title={
                    mediaLabels[item.kind] + ' · ' + item.result.relative_path.split(/[\\/]/).at(-1)
                  }
                >
                  <button
                    type="button"
                    aria-label={'预览保存文件：' + item.id}
                    aria-pressed={item.id === selected.id}
                    onClick={() => selectFile(item.id)}
                  >
                    <span className="saved-media-thumbnail-image">
                      {item.kind === MediaKind.MediaImage ? (
                        <img
                          src={downloadMediaURL(task.id, item.id, true)}
                          alt="图片缩略图"
                          loading="lazy"
                        />
                      ) : item.kind === MediaKind.MediaText ? (
                        <FileTextOutlined />
                      ) : (
                        <PlayCircleOutlined />
                      )}
                    </span>
                    <span className="saved-media-thumbnail-label">
                      <strong>{item.result.relative_path.split(/[\\/]/).at(-1)}</strong>
                      <small>
                        {mediaLabels[item.kind]} · {formatBytes(item.result.bytes)}
                      </small>
                    </span>
                  </button>
                </Tooltip>
              ))}
            {media.filter(
              (item) =>
                !search || item.result.relative_path.toLowerCase().includes(search.toLowerCase()),
            ).length > limit && <Button onClick={() => setLimit(limit + 60)}>更多文件</Button>}
            {search &&
              !media.some((item) =>
                item.result.relative_path.toLowerCase().includes(search.toLowerCase()),
              ) && <span className="workspace-muted">没有匹配文件</span>}
          </div>
        </aside>
      </div>
    </section>
  );
});
function TextPreview({ url }: { url: string }) {
  const [text, setText] = useState('');
  const [failed, setFailed] = useState(false);
  useEffect(() => {
    const controller = new AbortController();
    void fetch(url, { signal: controller.signal })
      .then(async (response) => {
        if (!response.ok) throw new Error('unavailable');
        const reader = response.body?.getReader();
        if (!reader) return response.text();
        const decoder = new TextDecoder();
        let result = '',
          size = 0;
        try {
          while (size < 256 * 1024) {
            const chunk = await reader.read();
            if (chunk.done) break;
            size += chunk.value.length;
            result += decoder.decode(chunk.value, { stream: true });
          }
          return result + decoder.decode();
        } finally {
          await reader.cancel();
        }
      })
      .then((value) => setText(value))
      .catch(() => {
        if (!controller.signal.aborted) setFailed(true);
      });
    return () => controller.abort();
  }, [url]);
  return failed ? (
    <Alert type="warning" title="正文文件不可用" />
  ) : (
    <pre className="saved-text">{text || '正在读取正文…'}</pre>
  );
}

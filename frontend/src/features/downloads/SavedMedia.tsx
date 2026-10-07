import { memo, useEffect, useState } from 'react';
import { Alert, App, Button, Image, Tooltip } from 'antd';
import {
  LeftOutlined,
  RightOutlined,
  PlayCircleOutlined,
  ExportOutlined,
  FileTextOutlined,
} from '@ant-design/icons';
import { ItemState, MediaKind, type DownloadTask, type DownloadItem } from '@/shared/contracts';
import { formatBytes } from '@/features/notes/labels';
import { downloadMediaURL, openDownloadFile } from './api';
import { mediaLabels } from './labels';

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
  const [selectedID, setSelectedID] = useState(initialFileID || '');
  const [errorID, setErrorID] = useState('');
  const [limit, setLimit] = useState(60);
  const [opening, setOpening] = useState(false);
  const selected = media.find((item) => item.id === selectedID) || media[0];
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
  const pair = task.live_pairs?.find((pair) => pair.static_keys?.includes(selected.asset_key));
  const motion = pair && media.find((item) => pair.motion_keys?.includes(item.asset_key));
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
      <div className="saved-media-toolbar">
        <span>
          {mediaLabels[selected.kind]} {index + 1} / {media.length}
        </span>
        <span>
          {selected.representation.width && selected.representation.height
            ? selected.representation.width + '×' + selected.representation.height + ' · '
            : ''}
          {selected.representation.codec_group || selected.representation.format || ''} ·{' '}
          {formatBytes(selected.result.bytes)}
        </span>
        <div>
          <Tooltip title="上一个">
            <Button
              icon={<LeftOutlined />}
              aria-label="上一个下载文件"
              disabled={index === 0}
              onClick={() => setSelectedID(media[index - 1].id)}
            />
          </Tooltip>
          <Tooltip title="下一个">
            <Button
              icon={<RightOutlined />}
              aria-label="下一个下载文件"
              disabled={index === media.length - 1}
              onClick={() => setSelectedID(media[index + 1].id)}
            />
          </Tooltip>
          <Button icon={<ExportOutlined />} loading={opening} onClick={() => void open()}>
            系统打开
          </Button>
        </div>
      </div>
      <div className="saved-media-stage">
        {errorID === selected.id ? (
          <Alert
            type="warning"
            title="文件不可用或格式不支持内置预览"
            action={<Button onClick={() => void open()}>系统打开</Button>}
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
          <video
            key={selected.id}
            src={url}
            controls
            preload="metadata"
            onError={() => setErrorID(selected.id)}
          />
        )}
      </div>
      <div className="saved-media-file-caption">
        <span title={selected.result.relative_path}>
          {selected.result.relative_path.split(/[\\/]/).at(-1)}
        </span>
        {motion && (
          <Button
            size="small"
            icon={<PlayCircleOutlined />}
            onClick={() => setSelectedID(motion.id)}
          >
            播放实况
          </Button>
        )}
      </div>
      <div className="saved-media-thumbnails">
        {media.slice(0, limit).map((item) => (
          <Tooltip
            key={item.id}
            title={mediaLabels[item.kind] + ' · ' + item.result.relative_path.split(/[\\/]/).at(-1)}
          >
            <button
              type="button"
              aria-label={'预览保存文件：' + item.id}
              aria-pressed={item.id === selected.id}
              onClick={() => setSelectedID(item.id)}
            >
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
            </button>
          </Tooltip>
        ))}
        {media.length > limit && <Button onClick={() => setLimit(limit + 60)}>更多文件</Button>}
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

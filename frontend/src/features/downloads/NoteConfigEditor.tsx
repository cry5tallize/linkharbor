import { useState } from 'react';
import {
  Alert,
  App,
  Button,
  Checkbox,
  Collapse,
  Form,
  Input,
  Select,
  Skeleton,
  Space,
  Tabs,
} from 'antd';
import { SafeTooltip as Tooltip } from '@/shared/components/SafeTooltip';
import { FolderOpenOutlined, ReloadOutlined } from '@ant-design/icons';
import { useQuery } from '@tanstack/react-query';
import { AppModal } from '@/shared/components/AppModal';
import { chooseOutputDirectory, getMediaCandidates } from '@/shared/bridge';
import { type DownloadConfig, MediaKind, DedupMode, ExistingPolicy } from '@/shared/contracts';
import { DownloadOptions } from './DownloadOptions';

export function NoteConfigEditor({
  value,
  onChange,
  snapshotID = '',
  compact = false,
}: {
  value: DownloadConfig;
  onChange: (value: DownloadConfig) => void;
  snapshotID?: string;
  compact?: boolean;
}) {
  const { message } = App.useApp();
  const catalog = useQuery({
    queryKey: ['media-candidates', snapshotID],
    enabled: !!snapshotID,
    queryFn: ({ signal }) => getMediaCandidates(snapshotID, signal),
    staleTime: Infinity,
  });
  const images = (catalog.data?.candidates || []).filter(
    (c, index, all) =>
      c.kind === MediaKind.MediaImage &&
      c.representation.image_index != null &&
      !all
        .slice(0, index)
        .some(
          (previous) =>
            previous.kind === MediaKind.MediaImage &&
            previous.representation.image_index === c.representation.image_index,
        ),
  );
  const excluded = value.selection.images.excluded_indices || [];
  const changeImages = (indices: number[]) =>
    onChange({
      ...value,
      schema_version: 2,
      selection: {
        ...value.selection,
        images: { ...value.selection.images, excluded_indices: indices },
      },
    });
  if (snapshotID && catalog.isPending) return <Skeleton active />;
  const options = (
    <>
      <DownloadOptions
        config={value}
        onChange={onChange}
        catalog={catalog.data}
        batch={!snapshotID}
        disabled={!!snapshotID && catalog.isError}
      />
      <Form.Item label="保存到" className="config-directory">
        <Space.Compact block>
          <Input
            aria-label="下载目录"
            value={value.output.directory}
            onChange={(e) =>
              onChange({ ...value, output: { ...value.output, directory: e.target.value } })
            }
          />
          <Tooltip title="选择文件夹">
            <Button
              icon={<FolderOpenOutlined />}
              aria-label="选择下载文件夹"
              onClick={() =>
                void chooseOutputDirectory()
                  .then((directory) => {
                    if (directory) onChange({ ...value, output: { ...value.output, directory } });
                  })
                  .catch((e: Error) => message.error(e.message))
              }
            />
          </Tooltip>
        </Space.Compact>
      </Form.Item>
      {!compact && (
        <Collapse
          ghost
          items={[
            {
              key: 'advanced',
              label: '高级选项',
              children: (
                <div className="config-advanced">
                  <label>
                    已有文件
                    <Select
                      value={value.output.existing_policy}
                      onChange={(existing_policy) =>
                        onChange({ ...value, output: { ...value.output, existing_policy } })
                      }
                      options={[
                        { value: ExistingPolicy.Overwrite, label: '完成后替换' },
                        { value: ExistingPolicy.SkipExisting, label: '跳过已有文件' },
                      ]}
                    />
                  </label>
                  <label>
                    下载历史
                    <Select
                      value={value.dedup.mode}
                      onChange={(mode) => onChange({ ...value, dedup: { ...value.dedup, mode } })}
                      options={[
                        { value: DedupMode.SameOutput, label: '复用有效文件' },
                        { value: DedupMode.DedupOff, label: '重新下载' },
                      ]}
                    />
                  </label>
                  {(['text', 'pretty', 'raw', 'manifest'] as const).map((key) => (
                    <Checkbox
                      key={key}
                      checked={value.media[key]}
                      onChange={(e) =>
                        onChange({ ...value, media: { ...value.media, [key]: e.target.checked } })
                      }
                    >
                      {
                        { text: '正文', pretty: '笔记JSON', raw: '原始响应', manifest: '文件清单' }[
                          key
                        ]
                      }
                    </Checkbox>
                  ))}
                </div>
              ),
            },
          ]}
        />
      )}
    </>
  );
  const imagePanel = (
    <>
      <div className="image-choice-toolbar">
        <Checkbox
          checked={excluded.length === 0}
          indeterminate={excluded.length > 0 && excluded.length < images.length}
          onChange={(e) =>
            changeImages(e.target.checked ? [] : images.map((c) => c.representation.image_index!))
          }
        >
          全选图片
        </Checkbox>
        <span>
          已选 {images.length - excluded.length} / {images.length} 张
        </span>
      </div>
      <div className="image-choice-grid">
        {images.map((c) => {
          const index = c.representation.image_index!;
          return (
            <label
              className={'image-choice' + (!excluded.includes(index) ? ' is-selected' : '')}
              key={index}
            >
              <img
                src={c.urls?.[0]}
                alt={'图片 ' + index}
                loading="lazy"
                referrerPolicy="no-referrer"
              />
              <Checkbox
                checked={!excluded.includes(index)}
                onChange={(e) =>
                  changeImages(
                    e.target.checked ? excluded.filter((v) => v !== index) : [...excluded, index],
                  )
                }
              >
                第 {index} 张{c.live_photo ? ' · 实况' : ''}
              </Checkbox>
            </label>
          );
        })}
      </div>
    </>
  );
  return (
    <div className="note-config-editor">
      {catalog.isError && (
        <Alert
          type="error"
          title="媒体规格加载失败"
          description={catalog.error.message}
          action={<Button onClick={() => void catalog.refetch()}>重试</Button>}
        />
      )}
      {images.length > 0 && catalog.data?.note_type !== 'video' ? (
        <Tabs
          items={[
            { key: 'general', label: '下载选项', children: options },
            { key: 'images', label: '图片选择', children: imagePanel },
          ]}
        />
      ) : (
        options
      )}
    </div>
  );
}
export function NoteConfigModal({
  open,
  value,
  defaults,
  snapshotID = '',
  title,
  onClose,
  onApply,
}: {
  open: boolean;
  value: DownloadConfig;
  defaults: DownloadConfig;
  snapshotID?: string;
  title: string;
  onClose: () => void;
  onApply: (value: DownloadConfig | null) => void;
}) {
  const [draft, setDraft] = useState(() => structuredClone(value));
  return (
    <AppModal
      title={title}
      open={open}
      width={680}
      onCancel={onClose}
      footer={
        <Space>
          <Button
            icon={<ReloadOutlined />}
            onClick={() => {
              setDraft(structuredClone(defaults));
              onApply(null);
              onClose();
            }}
          >
            恢复默认
          </Button>
          <Button onClick={onClose}>取消</Button>
          <Button
            type="primary"
            onClick={() => {
              onApply(draft);
              onClose();
            }}
          >
            应用配置
          </Button>
        </Space>
      }
      destroyOnHidden
    >
      <NoteConfigEditor snapshotID={snapshotID} value={draft} onChange={setDraft} />
    </AppModal>
  );
}

import { lazy, Suspense, useState } from 'react';
import { Alert, App, Button, Checkbox, Form, Input, Skeleton, Space, Tabs } from 'antd';
import { SafeTooltip as Tooltip } from '@/shared/components/SafeTooltip';
import { FolderOpenOutlined, ReloadOutlined } from '@ant-design/icons';
import { useQuery } from '@tanstack/react-query';
import { AppModal } from '@/shared/components/AppModal';
import { chooseOutputDirectory } from '@/shared/bridge';
import { getMediaCandidates } from './api';
import { type DownloadConfig, MediaKind } from '@/shared/contracts';
import { DownloadOptions, type MediaHints } from './DownloadOptions';
import { advancedSelectionLabels, clearAdvancedSelection } from './selection';

const loadAdvancedOptions = () => import('./AdvancedOptions');
const preloadAdvancedOptions = () => {
  void loadAdvancedOptions().catch(() => undefined);
};
const AdvancedOptions = lazy(() =>
  loadAdvancedOptions().then((module) => ({ default: module.AdvancedOptions })),
);

export function NoteConfigEditor({
  value,
  onChange,
  snapshotID = '',
  compact = false,
  disabled = false,
  hints,
}: {
  value: DownloadConfig;
  onChange: (value: DownloadConfig) => void;
  snapshotID?: string;
  compact?: boolean;
  disabled?: boolean;
  hints?: MediaHints;
}) {
  const { message } = App.useApp();
  const [advanced, setAdvanced] = useState(false);
  const filters = advancedSelectionLabels(value);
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
        disabled={disabled || (!!snapshotID && catalog.isError)}
        hints={catalog.data ? undefined : hints}
      />
      <Form.Item label="保存到" className="config-directory">
        <Space.Compact block>
          <Input
            aria-label="下载目录"
            disabled={disabled}
            value={value.output.directory}
            onChange={(e) =>
              onChange({ ...value, output: { ...value.output, directory: e.target.value } })
            }
          />
          <Tooltip title="选择文件夹">
            <Button
              disabled={disabled}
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
        <div className="download-advanced-controls">
          <Button
            type="text"
            disabled={disabled}
            onPointerEnter={preloadAdvancedOptions}
            onFocus={preloadAdvancedOptions}
            onClick={() => setAdvanced(true)}
          >
            高级选项{filters.length > 0 ? ' · 已启用 ' + filters.length + ' 项筛选' : ''}
          </Button>
          {filters.length > 0 && (
            <>
              <p className="workspace-muted">{filters.join(' · ')}</p>
              <Button
                size="small"
                disabled={disabled}
                onClick={() => onChange(clearAdvancedSelection(value))}
              >
                清除高级筛选
              </Button>
            </>
          )}
          {advanced && (
            <Suspense fallback={<Skeleton active paragraph={{ rows: 2 }} />}>
              <AdvancedOptions
                open
                onClose={() => setAdvanced(false)}
                config={value}
                snapshotID={snapshotID}
                batch={!snapshotID}
                onApply={onChange}
              />
            </Suspense>
          )}
        </div>
      )}
    </>
  );
  const imagePanel = (
    <>
      <div className="image-choice-toolbar">
        <Checkbox
          disabled={disabled}
          checked={excluded.length === 0}
          indeterminate={excluded.length > 0 && excluded.length < images.length}
          onChange={(e) =>
            changeImages(e.target.checked ? [] : images.map((c) => c.representation.image_index!))
          }
        >
          全选图片
        </Checkbox>
        <span>
          已选 {images.filter((c) => !excluded.includes(c.representation.image_index!)).length} /{' '}
          {images.length} 张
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
                src={c.preview_url}
                alt={'图片 ' + index}
                loading="lazy"
                referrerPolicy="no-referrer"
              />
              <Checkbox
                disabled={disabled}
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

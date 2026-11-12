import { useEffect, useRef, useState } from 'react';
import {
  Alert,
  App,
  Button,
  Card,
  Checkbox,
  Collapse,
  Empty,
  List,
  Select,
  Skeleton,
  Space,
  Tabs,
  Tag,
} from 'antd';
import { SafeTooltip as Tooltip } from '@/shared/components/SafeTooltip';
import {
  DownloadOutlined,
  LeftOutlined,
  RightOutlined,
  PauseOutlined,
  CaretRightOutlined,
  ReloadOutlined,
  StopOutlined,
  SettingOutlined,
  HistoryOutlined,
  SaveOutlined,
} from '@ant-design/icons';
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Link, useNavigate } from 'react-router';
import {
  CollectionMode,
  CollectionState,
  CollectionItemState,
  type CollectionItem,
  type CollectionJob,
  type DownloadConfig,
  type ConfiguredEntry,
} from '@/shared/contracts';
import { NoteCover } from '@/shared/components/NoteCover';
import { AuthorLink } from '@/shared/components/AuthorLink';
import { AppModal } from '@/shared/components/AppModal';
import { confirmWithWindowGuard } from '@/shared/overlay-state';
import { usePageFilters } from '@/shared/hooks/use-page-filters';
import {
  getParseDownloadDefaults,
  saveParseDownloadDefaults,
  listDownloadPresets,
  previewConfiguredPlans,
  createConfiguredTasks,
  ensureNoteCovers,
} from '@/shared/bridge';
import { NoteContent } from '@/features/notes/NoteContent';
import { NoteConfigModal } from '@/features/downloads/NoteConfigEditor';
import { applyConfigPatch, configPatch, type ConfigPatch } from '@/features/downloads/config-patch';
import { initialDownloadConfig, changeVideo, codecLabel } from '@/features/downloads/selection';
import { formatBytes, formatTime } from '@/features/notes/labels';
import { InputComposer } from './InputComposer';
import {
  getCollectionDefaults,
  listAccounts,
  listCollections,
  getCollection,
  getCollectionItems,
  getCollectionSources,
  pauseCollection,
  resumeCollection,
  retryCollection,
  cancelCollection,
} from './api';
import { collectionActive, collectionStates, collectionItemLabels } from './labels';

type Draft = { selected: Set<string> | null; patches: Map<string, ConfigPatch> };
const drafts = new Map<string, Draft>();
const emptyItems: CollectionItem[] = [];
const usable = (item: CollectionItem) =>
  !!item.snapshot_id &&
  [CollectionItemState.Complete, CollectionItemState.Incomplete].includes(item.state);

export function ParseWorkspace({ initialJobID = '' }: { initialJobID?: string }) {
  const { params, update } = usePageFilters();
  const navigate = useNavigate();
  const client = useQueryClient();
  const [historyOpen, setHistoryOpen] = useState(false);
  const accounts = useQuery({
    queryKey: ['accounts'],
    queryFn: ({ signal }) => listAccounts(signal),
  });
  const config = useQuery({
    queryKey: ['collection-defaults'],
    queryFn: ({ signal }) => getCollectionDefaults(signal),
    staleTime: Infinity,
  });
  const defaults = useQuery({
    queryKey: ['parse-download-defaults'],
    queryFn: ({ signal }) => getParseDownloadDefaults(signal),
    staleTime: 30000,
  });
  const history = useQuery({
    queryKey: ['collections'],
    queryFn: ({ signal }) => listCollections(signal),
    enabled: historyOpen,
    staleTime: 10000,
  });
  const jobID = params.get('job') || initialJobID;
  const job = useQuery({
    queryKey: ['collection', jobID],
    enabled: !!jobID,
    queryFn: ({ signal }) => getCollection(jobID, signal),
    refetchInterval: (q) => (q.state.data && collectionActive(q.state.data.state) ? 1500 : false),
  });
  const onCreated = (next: CollectionJob) => {
    client.setQueryData(['collection', next.id], next);
    void client.invalidateQueries({ queryKey: ['workspace'] });
    if (initialJobID) void navigate('/parse?job=' + next.id);
    else update({ job: next.id, mode: undefined });
  };
  return (
    <div className="page workspace-page parse-workspace parse-workbench">
      {accounts.isError && (
        <Alert
          type="error"
          title="账号加载失败"
          action={<Button onClick={() => void accounts.refetch()}>重试</Button>}
        />
      )}
      <div className="parse-top-tools">
        {config.isSuccess ? (
          <InputComposer
            defaults={config.data}
            accounts={accounts.data || []}
            onCreated={onCreated}
          />
        ) : config.isError ? (
          <Alert
            type="error"
            title="解析选项加载失败"
            action={<Button onClick={() => void config.refetch()}>重试</Button>}
          />
        ) : (
          <Skeleton active />
        )}
        {defaults.isSuccess ? (
          <DefaultConfigCard defaults={defaults.data}>
            {(value) => (
              <Results key={jobID || 'empty'} jobID={jobID} job={job.data} config={value} />
            )}
          </DefaultConfigCard>
        ) : defaults.isError ? (
          <Alert
            type="error"
            title="下载默认配置加载失败"
            action={<Button onClick={() => void defaults.refetch()}>重试</Button>}
          />
        ) : (
          <Skeleton active />
        )}
      </div>
      {job.isError && (
        <Alert
          type="error"
          title="解析记录加载失败"
          description={job.error.message}
          action={<Button onClick={() => void job.refetch()}>重试</Button>}
        />
      )}
      <Tooltip title="解析任务">
        <Button
          className="parse-history-button"
          icon={<HistoryOutlined />}
          aria-label="解析任务"
          onClick={() => setHistoryOpen(true)}
        />
      </Tooltip>
      <AppModal
        title="解析任务"
        open={historyOpen}
        onCancel={() => setHistoryOpen(false)}
        footer={null}
        width={720}
      >
        <List
          loading={history.isPending}
          dataSource={(history.data || []).filter((j) => j.state !== CollectionState.Succeeded)}
          locale={{ emptyText: '暂无待处理解析任务' }}
          renderItem={(item) => (
            <List.Item
              actions={[
                <Button
                  type="link"
                  key="open"
                  onClick={() => {
                    setHistoryOpen(false);
                    onCreated(item);
                  }}
                >
                  查看
                </Button>,
              ]}
            >
              <List.Item.Meta
                title={
                  (item.mode === CollectionMode.ModeUsers ? '用户来源' : '笔记解析') +
                  ' · ' +
                  item.completed +
                  ' 条已完成'
                }
                description={formatTime(item.created_at_ms)}
              />
              <Tag>{collectionStates[item.state].label}</Tag>
            </List.Item>
          )}
        />
        {history.isError && (
          <Alert
            type="error"
            title={history.error.message}
            action={<Button onClick={() => void history.refetch()}>重试</Button>}
          />
        )}
      </AppModal>
    </div>
  );
}

function DefaultConfigCard({
  defaults,
  children,
}: {
  defaults: DownloadConfig;
  children: (value: DownloadConfig) => React.ReactNode;
}) {
  const { message } = App.useApp();
  const [value, setValue] = useState(() => initialDownloadConfig(defaults, defaults));
  const [open, setOpen] = useState(false);
  const presets = useQuery({
    queryKey: ['download-presets'],
    queryFn: ({ signal }) => listDownloadPresets(signal),
    staleTime: 30000,
  });
  const save = useMutation({
    mutationFn: () => saveParseDownloadDefaults(value),
    onSuccess: () => void message.success('已设为解析默认'),
    onError: (e: Error) => void message.error(e.message),
  });
  return (
    <>
      <Card
        size="small"
        className="parse-default-card"
        title="默认下载配置"
        extra={
          <Space size={0}>
            <Tooltip title="设为解析默认">
              <Button
                type="text"
                icon={<SaveOutlined />}
                aria-label="设为解析默认"
                loading={save.isPending}
                onClick={() => save.mutate()}
              />
            </Tooltip>
            <Tooltip title="编辑默认配置">
              <Button
                type="text"
                icon={<SettingOutlined />}
                aria-label="编辑默认配置"
                onClick={() => setOpen(true)}
              />
            </Tooltip>
          </Space>
        }
      >
        <div className="default-config-summary">
          <Checkbox
            checked={value.media.video}
            onChange={(e) =>
              setValue({ ...value, media: { ...value.media, video: e.target.checked } })
            }
          >
            视频
          </Checkbox>
          <Checkbox
            checked={value.media.images}
            onChange={(e) =>
              setValue({ ...value, media: { ...value.media, images: e.target.checked } })
            }
          >
            普通图片
          </Checkbox>
        </div>
        <Space.Compact block>
          <Select
            aria-label="默认视频编码"
            value={value.selection.video.codec_groups?.[0] || ''}
            onChange={(codec) =>
              setValue(
                changeVideo(value, { codec_groups: codec ? [codec] : [], candidate_ids: [] }),
              )
            }
            options={[
              { value: '', label: '自动编码' },
              ...['h264', 'h265', 'av1', 'vp9'].map((codec) => ({
                value: codec,
                label: codecLabel(codec),
              })),
            ]}
          />
          <Select
            aria-label="默认视频清晰度"
            value={value.selection.video.max_short_edge || 0}
            onChange={(max_short_edge) =>
              setValue(changeVideo(value, { width: 0, height: 0, max_short_edge }))
            }
            options={[
              { value: 0, label: '最佳清晰度' },
              ...[2160, 1080, 720, 480].map((edge) => ({ value: edge, label: edge + 'p以内' })),
            ]}
          />
        </Space.Compact>
        <Select
          aria-label="下载预设"
          placeholder="使用预设"
          allowClear
          options={(presets.data || []).map((p) => ({ value: p.id, label: p.name }))}
          onChange={(id) => {
            const p = presets.data?.find((v) => v.id === id);
            if (p) {
              const next = initialDownloadConfig(defaults, p.config);
              if (!next.output.directory) next.output.directory = defaults.output.directory;
              setValue(next);
            }
          }}
        />
        <TypographyPath path={value.output.directory} />
        {open && (
          <NoteConfigModal
            open
            value={value}
            defaults={defaults}
            title="默认下载配置"
            onClose={() => setOpen(false)}
            onApply={(next) => setValue(next || defaults)}
          />
        )}
      </Card>
      {children(value)}
    </>
  );
}
function TypographyPath({ path }: { path: string }) {
  return (
    <span className="default-output-path" title={path}>
      {path}
    </span>
  );
}

function Results({
  jobID,
  job,
  config,
}: {
  jobID: string;
  job?: CollectionJob;
  config: DownloadConfig;
}) {
  const { message, modal } = App.useApp();
  const client = useQueryClient();
  const saved = drafts.get(jobID);
  const [selection, setSelection] = useState<Set<string> | null>(saved?.selected || null);
  const [patches, setPatches] = useState(saved?.patches || new Map<string, ConfigPatch>());
  const [filter, setFilter] = useState<'all' | 'success' | 'failed'>('all');
  const [page, setPage] = useState(1);
  const [focus, setFocus] = useState<{ item: CollectionItem; mode: 'detail' | 'config' }>();
  const [submitted, setSubmitted] = useState('');
  const [batchID, setBatchID] = useState('');
  const request = useRef({ key: '', id: '' });
  const active = !!job && collectionActive(job.state);
  const sources = useQuery({
    queryKey: ['collection-sources', jobID, job?.revision],
    enabled:
      !!jobID &&
      !!job &&
      !active &&
      [CollectionState.Failed, CollectionState.Partial, CollectionState.Limited].includes(
        job.state,
      ),
    queryFn: ({ signal }) => getCollectionSources(jobID, signal),
    staleTime: 30000,
  });
  const sourceFailures = (sources.data || []).filter((source) => source.failure);
  const items = useInfiniteQuery({
    queryKey: ['collection-items', jobID, filter],
    enabled: !!jobID,
    initialPageParam: 0,
    queryFn: ({ pageParam, signal }) =>
      getCollectionItems(
        {
          job_id: jobID,
          limit: 50,
          after_ordinal: pageParam,
          state:
            filter === 'failed' ? CollectionItemState.ItemFailed : CollectionItemState.ItemUnknown,
          usable_only: filter === 'success',
        },
        signal,
      ),
    getNextPageParam: (p) => (p.has_more ? p.next_ordinal : undefined),
    staleTime: 30000,
  });
  useEffect(() => {
    if (job?.revision) {
      void client.invalidateQueries({ queryKey: ['collection-items', jobID] });
      void client.invalidateQueries({ queryKey: ['notes'] });
      void client.invalidateQueries({ queryKey: ['workspace'] });
    }
  }, [client, jobID, job?.revision]);
  useEffect(() => {
    drafts.set(jobID, { selected: selection, patches });
    if (drafts.size > 16) drafts.delete(drafts.keys().next().value!);
  }, [jobID, selection, patches]);
  const pages = items.data?.pages || [];
  const current = Math.min(page, Math.max(1, pages.length));
  const rows = pages[current - 1]?.items || emptyItems;
  const allScopes = client.getQueriesData<NonNullable<typeof items.data>>({
    queryKey: ['collection-items', jobID],
  });
  const loaded = [
    ...new Map(
      allScopes
        .flatMap(([, data]) => data?.pages.flatMap((p) => p.items || []) || [])
        .filter(usable)
        .map((i) => [i.snapshot_id, i]),
    ).values(),
  ];
  const selected =
    selection || new Set((pages[0]?.items || []).filter(usable).map((i) => i.snapshot_id));
  const targets = loaded.filter((i) => selected.has(i.snapshot_id));
  const entries: ConfiguredEntry[] = targets.map((i) => ({
    snapshot_id: i.snapshot_id,
    config: applyConfigPatch(config, patches.get(i.snapshot_id)),
  }));
  const liveKey = JSON.stringify(entries);
  const [settled, setSettled] = useState(liveKey);
  useEffect(() => {
    const timer = setTimeout(() => setSettled(liveKey), 250);
    return () => clearTimeout(timer);
  }, [liveKey]);
  const preview = useQuery({
    queryKey: ['configured-preview', settled],
    enabled: entries.length > 0,
    queryFn: ({ signal }) =>
      previewConfiguredPlans(JSON.parse(settled) as ConfiguredEntry[], signal),
    staleTime: Infinity,
    gcTime: 60000,
    retry: false,
  });
  const ready =
    settled === liveKey && preview.isSuccess && !preview.isFetching && entries.length > 0;
  const problems = ready ? (preview.data || []).filter((p) => p.error) : [];
  const create = useMutation({
    mutationFn: () => {
      setSelection(new Set(selected));
      const frozen = entries.map((entry) => ({
        ...entry,
        expected_plan_hash:
          preview.data?.find((p) => p.snapshot_id === entry.snapshot_id)?.hash || '',
      }));
      if (request.current.key !== liveKey)
        request.current = { key: liveKey, id: crypto.randomUUID() };
      return createConfiguredTasks(frozen, request.current.id);
    },
    onSuccess: (batch) => {
      setSubmitted(liveKey);
      setBatchID(batch.id);
      void client.invalidateQueries({ queryKey: ['downloads'] });
      void message.success('已加入下载队列');
    },
    onError: (e: Error) => void message.error(e.message),
  });
  const action = useMutation({
    mutationFn: (kind: 'pause' | 'resume' | 'retry' | 'cancel') =>
      ({
        pause: pauseCollection,
        resume: resumeCollection,
        retry: retryCollection,
        cancel: cancelCollection,
      })[kind](jobID),
    onSuccess: () => void client.invalidateQueries({ queryKey: ['collection', jobID] }),
    onError: (e: Error) => void message.error(e.message),
  });
  function choose(id: string, checked: boolean) {
    setSelection((old) => {
      const next = new Set(old || selected);
      if (checked && next.size < 200) next.add(id);
      else if (!checked) next.delete(id);
      return next;
    });
  }
  const all =
    rows.filter(usable).length > 0 && rows.filter(usable).every((i) => selected.has(i.snapshot_id));
  async function nextPage() {
    if (current < pages.length) setPage(current + 1);
    else {
      const result = await items.fetchNextPage();
      if (!result.isError) setPage(current + 1);
    }
  }
  useEffect(() => {
    const ids = rows.filter(usable).map((i) => i.note_id);
    if (ids.length) void ensureNoteCovers(ids).catch(() => undefined);
  }, [rows]);
  const finalConfig = focus
    ? applyConfigPatch(config, patches.get(focus.item.snapshot_id))
    : config;
  return (
    <section className="parse-results-workbench">
      <div className="parse-result-toolbar">
        <Tabs
          activeKey={filter}
          onChange={(key) => {
            setSelection(new Set(selected));
            setFilter(key as typeof filter);
            setPage(1);
          }}
          items={[
            { key: 'all', label: '全部' },
            { key: 'success', label: '可下载' },
            { key: 'failed', label: '失败' },
          ]}
        />
        {job && (
          <Space wrap>
            <Tag color={collectionStates[job.state].color}>{collectionStates[job.state].label}</Tag>
            <span>
              {job.completed} 已解析{job.failed_items ? ' · ' + job.failed_items + ' 失败' : ''}
            </span>
            {active && (
              <Tooltip title="暂停解析">
                <Button
                  icon={<PauseOutlined />}
                  onClick={() => action.mutate('pause')}
                  disabled={action.isPending}
                />
              </Tooltip>
            )}
            {[CollectionState.Paused, CollectionState.Interrupted].includes(job.state) && (
              <Button icon={<CaretRightOutlined />} onClick={() => action.mutate('resume')}>
                继续
              </Button>
            )}
            {[CollectionState.Partial, CollectionState.Failed].includes(job.state) && (
              <Button icon={<ReloadOutlined />} onClick={() => action.mutate('retry')}>
                重试失败
              </Button>
            )}
            {active && (
              <Tooltip title="取消解析">
                <Button
                  icon={<StopOutlined />}
                  onClick={() =>
                    confirmWithWindowGuard(modal, {
                      title: '取消本次解析？',
                      content: '已解析笔记会保留。',
                      onOk: () => action.mutateAsync('cancel'),
                    })
                  }
                />
              </Tooltip>
            )}
          </Space>
        )}
      </div>
      <div className="parse-results-scroll" role="region" aria-label="解析结果">
        {!!sourceFailures.length && (
          <Collapse
            items={[
              {
                key: 'sources',
                label: sourceFailures.length + ' 个输入未完成',
                children: (
                  <List
                    size="small"
                    dataSource={sourceFailures}
                    pagination={{ pageSize: 10, hideOnSinglePage: true }}
                    renderItem={(source) => (
                      <List.Item>
                        输入 {source.index}：{source.failure?.message}
                      </List.Item>
                    )}
                  />
                ),
              },
            ]}
          />
        )}
        {sources.isError && (
          <Alert
            type="warning"
            title="输入错误详情读取失败"
            action={<Button onClick={() => void sources.refetch()}>重试</Button>}
          />
        )}
        {job?.failure && <Alert type="warning" title={job.failure.message} />}
        {job?.limit_reason && <Alert type="info" title={job.limit_reason} />}
        {items.isError && (
          <Alert
            type="error"
            title="结果加载失败"
            description={items.error.message}
            action={<Button onClick={() => void items.refetch()}>重试</Button>}
          />
        )}
        {!jobID ? (
          <Empty description="暂无解析结果" />
        ) : items.isPending ? (
          <Skeleton active />
        ) : !rows.length ? (
          <Empty description={active ? '正在解析' : '没有匹配的结果'} />
        ) : (
          <div className="parse-results-grid">
            {rows.map((item) => (
              <Card
                size="small"
                className={
                  'parse-result-card' + (selected.has(item.snapshot_id) ? ' is-selected' : '')
                }
                key={item.id}
                cover={
                  <div className="parse-result-cover-wrap">
                    <button
                      type="button"
                      className="parse-result-cover"
                      disabled={!usable(item)}
                      aria-label={'选择笔记：' + (item.title || item.note_id)}
                      onClick={() => choose(item.snapshot_id, !selected.has(item.snapshot_id))}
                    >
                      <NoteCover
                        src={item.cover_url}
                        title={item.title}
                        noteID={item.note_id}
                        version={item.snapshot_id}
                      />
                    </button>
                    {usable(item) && (
                      <Checkbox
                        className="note-card-checkbox"
                        checked={selected.has(item.snapshot_id)}
                        disabled={selected.size >= 200 && !selected.has(item.snapshot_id)}
                        aria-label={'选择解析笔记：' + (item.title || item.note_id)}
                        onChange={(e) => choose(item.snapshot_id, e.target.checked)}
                      />
                    )}
                  </div>
                }
              >
                <button
                  type="button"
                  className="workspace-title-button parse-card-title"
                  disabled={!usable(item)}
                  onClick={() => choose(item.snapshot_id, !selected.has(item.snapshot_id))}
                >
                  {item.title || item.note_id}
                </button>
                <AuthorLink
                  platform={item.platform}
                  userID={item.author_id}
                  name={item.author_name}
                  avatarURL={item.author_avatar}
                  accountID={item.account_id}
                />
                <div className="parse-card-config-summary">
                  {item.raw_kind === 'video' ? '视频' : item.image_count + ' 张图片'}
                  {patches.has(item.snapshot_id) ? ' · 已自定义' : ' · 默认配置'}
                </div>
                {usable(item) ? (
                  <div className="parse-card-footer">
                    <Button
                      type="text"
                      size="small"
                      icon={<SettingOutlined />}
                      onClick={() => {
                        setSelection(new Set(selected));
                        setFocus({ item, mode: 'config' });
                      }}
                    >
                      下载配置
                    </Button>
                    <Button
                      type="link"
                      size="small"
                      onClick={() => setFocus({ item, mode: 'detail' })}
                    >
                      查看详情
                    </Button>
                  </div>
                ) : (
                  <Alert
                    type={item.failure ? 'error' : 'info'}
                    title={item.failure?.message || collectionItemLabels[item.state]}
                    showIcon
                  />
                )}
              </Card>
            ))}
          </div>
        )}
      </div>
      <footer className="parse-submit-footer">
        <div className="parse-selection-tools">
          <Checkbox
            checked={all}
            indeterminate={!all && rows.some((i) => selected.has(i.snapshot_id))}
            disabled={!rows.some(usable) || create.isPending}
            onChange={(e) => {
              const next = new Set(selected);
              for (const i of rows.filter(usable)) {
                if (e.target.checked && next.size < 200) next.add(i.snapshot_id);
                else if (!e.target.checked) next.delete(i.snapshot_id);
              }
              setSelection(next);
            }}
          >
            全选本页
          </Checkbox>
          <span>已选 {selected.size}</span>
          {!!selected.size && (
            <Button type="text" size="small" onClick={() => setSelection(new Set())}>
              清除
            </Button>
          )}
        </div>
        <div className="parse-plan-status">
          {preview.isError ? (
            <Button type="link" danger onClick={() => void preview.refetch()}>
              计划失败，重试
            </Button>
          ) : problems.length ? (
            <Tooltip title={problems.map((p) => p.error).join('；')}>
              <span>{problems.length} 条需调整</span>
            </Tooltip>
          ) : entries.length ? (
            ready ? (
              <span>
                {preview.data?.reduce((n, p) => n + (p.plan.files?.length || 0), 0)} 个文件 · 已知{' '}
                {formatBytes((preview.data || []).reduce((n, p) => n + p.plan.known_bytes, 0))}
              </span>
            ) : (
              <span>准备下载计划…</span>
            )
          ) : null}
        </div>
        <Space>
          <Tooltip title="上一页">
            <Button
              icon={<LeftOutlined />}
              aria-label="上一页解析结果"
              disabled={current <= 1 || items.isFetching}
              onClick={() => setPage(current - 1)}
            />
          </Tooltip>
          <span>{current}</span>
          <Tooltip title="下一页">
            <Button
              icon={<RightOutlined />}
              aria-label="下一页解析结果"
              disabled={items.isFetching || !(current < pages.length || items.hasNextPage)}
              onClick={() => void nextPage()}
            />
          </Tooltip>
        </Space>
        {submitted === liveKey && batchID ? (
          <Link className="parse-submitted-link" to={'/downloads?batch=' + batchID}>
            已加入队列 · 查看任务
          </Link>
        ) : (
          <Button
            type="primary"
            icon={<DownloadOutlined />}
            disabled={!ready || !!problems.length}
            loading={create.isPending}
            onClick={() => create.mutate()}
          >
            下载所选 {entries.length} 条
          </Button>
        )}
      </footer>
      {focus?.mode === 'detail' && (
        <AppModal
          title={focus.item.title || '笔记详情'}
          open
          width={1040}
          onCancel={() => setFocus(undefined)}
          footer={
            <Space>
              <Button
                onClick={() => {
                  const index = loaded.findIndex((i) => i.snapshot_id === focus.item.snapshot_id);
                  if (index > 0) setFocus({ item: loaded[index - 1], mode: 'detail' });
                }}
                disabled={loaded[0]?.snapshot_id === focus.item.snapshot_id}
                icon={<LeftOutlined />}
              />
              <Button
                onClick={() => {
                  const index = loaded.findIndex((i) => i.snapshot_id === focus.item.snapshot_id);
                  if (index < loaded.length - 1)
                    setFocus({ item: loaded[index + 1], mode: 'detail' });
                }}
                disabled={loaded.at(-1)?.snapshot_id === focus.item.snapshot_id}
                icon={<RightOutlined />}
              />
              <Button
                icon={<SettingOutlined />}
                onClick={() => {
                  setSelection(new Set(selected));
                  setFocus({ ...focus, mode: 'config' });
                }}
              >
                下载配置
              </Button>
            </Space>
          }
          destroyOnHidden
        >
          <NoteContent key={focus.item.snapshot_id} snapshotID={focus.item.snapshot_id} />
        </AppModal>
      )}
      {focus?.mode === 'config' && (
        <NoteConfigModal
          key={focus.item.snapshot_id}
          open
          value={finalConfig}
          defaults={config}
          snapshotID={focus.item.snapshot_id}
          title={'下载配置 · ' + (focus.item.title || focus.item.note_id)}
          onClose={() => setFocus(undefined)}
          onApply={(next) =>
            setPatches((old) => {
              const updated = new Map(old);
              if (next) updated.set(focus.item.snapshot_id, configPatch(config, next));
              else updated.delete(focus.item.snapshot_id);
              return updated;
            })
          }
        />
      )}
    </section>
  );
}

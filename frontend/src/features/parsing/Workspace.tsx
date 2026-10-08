import { useEffect, useState } from 'react';
import {
  Alert,
  App,
  Button,
  Checkbox,
  Collapse,
  Drawer,
  Skeleton,
  Space,
  Tag,
  Tooltip,
} from 'antd';
import {
  ArrowRightOutlined,
  PauseOutlined,
  CaretRightOutlined,
  ReloadOutlined,
  StopOutlined,
  EditOutlined,
  LinkOutlined,
  DownloadOutlined,
  LeftOutlined,
  RightOutlined,
} from '@ant-design/icons';
import { useInfiniteQuery, useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from 'react-router';
import {
  AccountStatus,
  CollectionMode,
  CollectionState,
  CollectionItemState,
  SourceState,
  type CollectionItem,
  type CollectionJob,
} from '@/shared/contracts';
import { WorkspaceEmpty } from '@/shared/components/Workspace';
import { NoteCover } from '@/shared/components/NoteCover';
import { UserAvatar } from '@/shared/components/UserAvatar';
import { AuthorLink } from '@/shared/components/AuthorLink';
import { confirmWithWindowGuard } from '@/shared/overlay-state';
import { usePageFilters } from '@/shared/hooks/use-page-filters';
import { DownloadPanel } from '@/features/downloads/DownloadPanel';
import { listParseJobs } from '@/features/notes/api';
import { parseStates, isActiveParse, formatTime } from '@/features/notes/labels';
import { InputComposer } from './InputComposer';
import { NotePreview } from './NotePreview';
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

const usable = (item: CollectionItem) =>
  !!item.snapshot_id &&
  [CollectionItemState.Complete, CollectionItemState.Incomplete].includes(item.state);
const workspaceSelections = new Map<string, Set<string>>();
export function ParseWorkspace({ initialJobID = '' }: { initialJobID?: string }) {
  const { message, modal } = App.useApp();
  const client = useQueryClient();
  const navigate = useNavigate();
  const { params, update } = usePageFilters();
  const jobID = params.get('job') || initialJobID;
  const [chosenMode, setChosenMode] = useState<CollectionMode>();
  const [editing, setEditing] = useState(false);
  const [recentOpen, setRecentOpen] = useState(false);
  const config = useQuery({
    queryKey: ['collection-defaults'],
    queryFn: ({ signal }) => getCollectionDefaults(signal),
    staleTime: Infinity,
  });
  const accounts = useQuery({
    queryKey: ['accounts'],
    queryFn: ({ signal }) => listAccounts(signal),
  });
  const job = useQuery({
    queryKey: ['collection', jobID],
    enabled: !!jobID,
    queryFn: ({ signal }) => getCollection(jobID, signal),
    staleTime: 0,
    refetchInterval: (q) => (q.state.data && collectionActive(q.state.data.state) ? 1000 : false),
  });
  const active = !!job.data && collectionActive(job.data.state);
  useEffect(() => {
    if (job.data?.completed) {
      void client.invalidateQueries({ queryKey: ['notes'] });
      void client.invalidateQueries({ queryKey: ['workspace'] });
    }
  }, [client, job.data?.completed]);
  const mode =
    chosenMode ||
    job.data?.mode ||
    (params.get('mode') === 'users' ? CollectionMode.ModeUsers : CollectionMode.ModeNotes);
  const recent = useQuery({
    queryKey: ['collections'],
    queryFn: ({ signal }) => listCollections(signal),
    staleTime: 10000,
  });
  const legacy = useQuery({
    queryKey: ['parse-jobs'],
    queryFn: ({ signal }) => listParseJobs(signal),
    staleTime: 10000,
    refetchInterval: (q) =>
      q.state.data?.some((item) => isActiveParse(item.state)) ? 2000 : false,
  });
  const action = useMutation({
    mutationFn: (kind: 'pause' | 'resume' | 'retry' | 'cancel') =>
      ({
        pause: pauseCollection,
        resume: resumeCollection,
        retry: retryCollection,
        cancel: cancelCollection,
      })[kind](jobID),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: ['collection', jobID] });
      void client.invalidateQueries({ queryKey: ['collections'] });
    },
    onError: (error: Error) => {
      void message.error(error.message);
    },
  });
  const onCreated = (next: CollectionJob) => {
    void client.invalidateQueries({ queryKey: ['workspace'] });
    client.setQueryData(['collection', next.id], next);
    setChosenMode(next.mode);
    setEditing(false);
    setRecentOpen(false);
    if (initialJobID) void navigate('/parse?job=' + next.id);
    else update({ job: next.id, mode: undefined });
  };
  const visibleRecent = recentOpen ? recent.data || [] : (recent.data || []).slice(0, 4);
  const focusedLegacy = legacy.data?.find((item) => item.id === params.get('legacy'));
  return (
    <div className="page workspace-page calm-page parse-workspace">
      {jobID && (
        <div className="content-toolbar parse-content-toolbar">
          <div className="content-toolbar-actions">
            {jobID && (
              <Button
                type="text"
                icon={<EditOutlined />}
                onClick={() => setEditing((value) => !value)}
              >
                {editing ? '收起输入' : '编辑输入'}
              </Button>
            )}
            <Button
              type="text"
              icon={<LinkOutlined />}
              onClick={() => {
                if (initialJobID) void navigate('/parse');
                else update({ job: undefined });
                setEditing(false);
              }}
            >
              新解析
            </Button>
          </div>
        </div>
      )}
      {accounts.isError && (
        <Alert
          type="error"
          title="账号加载失败"
          description={accounts.error.message}
          action={<Button onClick={() => void accounts.refetch()}>重试</Button>}
        />
      )}
      {focusedLegacy && (
        <Alert
          className="workspace-alert"
          type={focusedLegacy.failure ? 'warning' : 'info'}
          title={'单条解析 · ' + parseStates[focusedLegacy.state].label}
          description={focusedLegacy.failure?.message || focusedLegacy.note_id}
          action={
            focusedLegacy.snapshot_id ? (
              <Button
                onClick={() =>
                  void navigate(
                    '/notes/' + focusedLegacy.note_id + '?snapshot=' + focusedLegacy.snapshot_id,
                  )
                }
              >
                查看笔记
              </Button>
            ) : undefined
          }
        />
      )}
      {!accounts.isPending &&
        !accounts.isError &&
        !accounts.data?.some(
          (account) =>
            account.enabled &&
            account.has_cookie &&
            ![
              AccountStatus.Expired,
              AccountStatus.Restricted,
              AccountStatus.Disabled,
              AccountStatus.Error,
            ].includes(account.status),
        ) && (
          <Alert
            className="workspace-alert"
            type="info"
            title="需要一个可用的解析账号"
            action={<Button onClick={() => void navigate('/accounts')}>添加或校验账号</Button>}
          />
        )}
      <div hidden={!!jobID && !editing}>
        {config.isPending ? (
          <Skeleton active paragraph={{ rows: 4 }} />
        ) : config.isError ? (
          <Alert
            type="error"
            title="解析选项加载失败"
            description={config.error.message}
            action={<Button onClick={() => void config.refetch()}>重试</Button>}
          />
        ) : (
          <InputComposer
            mode={mode}
            onMode={setChosenMode}
            defaults={config.data}
            accounts={accounts.data || []}
            onCreated={onCreated}
          />
        )}
      </div>
      {jobID && (
        <>
          <div className="parse-job-toolbar">
            <div>
              <Tag color={job.data ? collectionStates[job.data.state].color : undefined}>
                {job.data ? collectionStates[job.data.state].label : '读取结果'}
              </Tag>
              <span>
                {job.data?.mode === CollectionMode.ModeUsers ? '用户主页' : '笔记链接'}
                {job.data && ' · ' + job.data.source_count + ' 个来源'}
              </span>
              {job.data && (
                <small>
                  {job.data.completed} 条已完成
                  {job.data.failed_items > 0 && ' · ' + job.data.failed_items + ' 条失败'}
                  {active && ' · 已发现 ' + job.data.discovered + ' 条'}
                </small>
              )}
            </div>
            <Space size={8}>
              {active && (
                <Button
                  size="small"
                  icon={<PauseOutlined />}
                  disabled={action.isPending}
                  onClick={() => action.mutate('pause')}
                >
                  暂停
                </Button>
              )}
              {job.data &&
                [CollectionState.Paused, CollectionState.Interrupted].includes(job.data.state) && (
                  <Button
                    size="small"
                    icon={<CaretRightOutlined />}
                    disabled={action.isPending}
                    onClick={() => action.mutate('resume')}
                  >
                    继续解析
                  </Button>
                )}
              {job.data &&
                [CollectionState.Failed, CollectionState.Partial].includes(job.data.state) && (
                  <Button
                    size="small"
                    icon={<ReloadOutlined />}
                    disabled={action.isPending}
                    onClick={() => action.mutate('retry')}
                  >
                    重试失败项
                  </Button>
                )}
              {job.data &&
                [
                  CollectionState.Queued,
                  CollectionState.Running,
                  CollectionState.Paused,
                  CollectionState.Interrupted,
                ].includes(job.data.state) && (
                  <Button
                    size="small"
                    type="text"
                    icon={<StopOutlined />}
                    disabled={action.isPending}
                    onClick={() =>
                      confirmWithWindowGuard(modal, {
                        title: '取消本次解析？',
                        content: '已解析的笔记会保留。',
                        okText: '取消解析',
                        cancelText: '继续解析',
                        onOk: () => action.mutateAsync('cancel'),
                      })
                    }
                  >
                    取消
                  </Button>
                )}
            </Space>
          </div>
          {job.isError ? (
            <Alert
              type="error"
              title="解析记录加载失败"
              description={job.error.message}
              action={<Button onClick={() => void job.refetch()}>重试</Button>}
            />
          ) : (
            <WorkspaceResults
              key={jobID}
              jobID={jobID}
              job={job.data}
              active={active}
              revision={job.data?.revision}
            />
          )}
        </>
      )}
      {(!!recent.data?.length || !!legacy.data?.length) && (
        <section className="parse-recent">
          <div className="parse-recent-heading">
            <h2>最近解析</h2>
            <Button type="text" size="small" onClick={() => setRecentOpen((value) => !value)}>
              {recentOpen ? '收起' : '查看全部'}
            </Button>
          </div>
          <div className="parse-recent-list">
            {visibleRecent.map((item) => (
              <button
                type="button"
                className={item.id === jobID ? 'parse-recent-row is-current' : 'parse-recent-row'}
                key={item.id}
                onClick={() => {
                  setEditing(false);
                  if (initialJobID) void navigate('/parse?job=' + item.id);
                  else update({ job: item.id });
                }}
              >
                <span>
                  {item.mode === CollectionMode.ModeUsers
                    ? '用户主页'
                    : item.source_count > 1
                      ? '多条笔记'
                      : '单条笔记'}{' '}
                  · {item.completed} 条已解析
                </span>
                <small>{formatTime(item.created_at_ms)}</small>
                <span>{collectionStates[item.state].label}</span>
                <ArrowRightOutlined />
              </button>
            ))}
            {(recentOpen ? legacy.data || [] : (legacy.data || []).slice(0, 2)).map((item) => (
              <button
                type="button"
                className="parse-recent-row"
                key={item.id}
                disabled={!item.snapshot_id}
                onClick={() =>
                  void navigate('/notes/' + item.note_id + '?snapshot=' + item.snapshot_id)
                }
              >
                <span>旧版单条记录 · {item.note_id}</span>
                <small>{formatTime(item.created_at_ms)}</small>
                <span>{parseStates[item.state].label}</span>
                <ArrowRightOutlined />
              </button>
            ))}
          </div>
        </section>
      )}
    </div>
  );
}
function WorkspaceResults({
  jobID,
  job,
  active,
  revision,
}: {
  jobID: string;
  job?: CollectionJob;
  active: boolean;
  revision?: number;
}) {
  const client = useQueryClient();
  const [focusedID, setFocusedID] = useState('');
  const [selection, setSelection] = useState(
    () => workspaceSelections.get(jobID) || new Set<string>(),
  );
  const [downloadIDs, setDownloadIDs] = useState<string[]>([]);
  const [downloadOpen, setDownloadOpen] = useState(false);
  useEffect(() => {
    workspaceSelections.set(jobID, selection);
    if (workspaceSelections.size > 16)
      workspaceSelections.delete(workspaceSelections.keys().next().value!);
  }, [jobID, selection]);
  const [filter, setFilter] = useState<'all' | 'success' | 'failed'>('all');
  const items = useInfiniteQuery({
    queryKey: ['collection-items', jobID],
    initialPageParam: {
      job_id: jobID,
      limit: 50,
      after_ordinal: 0,
      state: CollectionItemState.ItemUnknown,
    },
    queryFn: ({ pageParam, signal }) => getCollectionItems(pageParam, signal),
    staleTime: 0,
    getNextPageParam: (page) =>
      page.has_more
        ? {
            job_id: jobID,
            limit: 50,
            after_ordinal: page.next_ordinal,
            state: CollectionItemState.ItemUnknown,
          }
        : undefined,
  });
  useEffect(() => {
    void client.invalidateQueries({ queryKey: ['collection-items', jobID] });
    if (revision !== undefined && !active) void client.invalidateQueries({ queryKey: ['notes'] });
  }, [client, jobID, revision, active]);
  const sources = useQuery({
    queryKey: ['collection-sources', jobID],
    enabled: !!job && !active,
    queryFn: ({ signal }) => getCollectionSources(jobID, signal),
    staleTime: 0,
  });
  const rows = items.data?.pages.flatMap((page) => page.items || []) || [];
  const successful = rows.filter(usable);
  const filtered = rows.filter((item) =>
    filter === 'success'
      ? usable(item)
      : filter === 'failed'
        ? item.state === CollectionItemState.ItemFailed
        : true,
  );
  const selected = successful.filter((item) => selection.has(item.snapshot_id));
  const autoSingle = rows.length === 1 && successful.length === 1 && !items.hasNextPage && !active;
  const focus = successful.find((item) => item.snapshot_id === focusedID);
  const targets = autoSingle
    ? [successful[0]]
    : successful.filter((item) => downloadIDs.includes(item.snapshot_id));
  const openDownload = (ids: string[]) => {
    setDownloadIDs(ids);
    setDownloadOpen(true);
  };
  const hint = {
    images: targets.some(
      (item) => item.image_count > item.live_photo_count && item.raw_kind !== 'video',
    ),
    videos: targets.some((item) => item.video_stream_count > 0),
    covers: targets.some((item) => item.image_count > 0 && item.raw_kind === 'video'),
    live: targets.some((item) => item.has_live_photo),
  };
  const failures =
    sources.data?.filter((source) => source.state === SourceState.SourceFailed || source.failure) ||
    [];
  const choose = (item: CollectionItem, checked: boolean) =>
    setSelection((current) => {
      const next = new Set(current);
      if (checked && next.size < 200) next.add(item.snapshot_id);
      if (!checked) next.delete(item.snapshot_id);
      return next;
    });
  const chooseAll = (checked: boolean) =>
    setSelection((current) => {
      const next = new Set(current);
      for (const item of filtered.filter(usable)) {
        if (checked && next.size < 200) next.add(item.snapshot_id);
        if (!checked) next.delete(item.snapshot_id);
      }
      return next;
    });
  return (
    <section className="parse-result-section">
      {job?.mode === CollectionMode.ModeUsers && !!sources.data?.length && (
        <div className="parse-source-users">
          {sources.data.map((source) => (
            <AuthorLink
              key={source.id}
              userID={source.target_id}
              name={source.user_name || source.target_id}
              accountID={source.account_id}
            />
          ))}
        </div>
      )}
      {job?.limit_reason && (
        <Alert
          className="workspace-alert"
          type="info"
          title="达到本次解析范围"
          description={job.limit_reason}
        />
      )}
      {job?.failure && (
        <Alert className="workspace-alert" type="warning" title={job.failure.message} />
      )}
      {failures.length > 0 && (
        <Collapse
          className="workspace-alert"
          items={[
            {
              key: 'sources',
              label: failures.length + ' 个来源未能完成',
              children: failures.map((source) => (
                <p key={source.id}>
                  输入 {source.index} ·{' '}
                  {source.failure?.message || source.limit_reason || '来源解析失败'}
                </p>
              )),
            },
          ]}
        />
      )}
      {rows.length > 1 && (
        <div className="parse-results-heading">
          <div className="parse-result-filters">
            {[
              { value: 'all', label: '全部结果' },
              { value: 'success', label: '可下载' },
              { value: 'failed', label: '失败' },
            ].map((tab) => (
              <button
                type="button"
                aria-pressed={filter === tab.value}
                className={filter === tab.value ? 'is-active' : ''}
                key={tab.value}
                onClick={() => setFilter(tab.value as typeof filter)}
              >
                {tab.label}
              </button>
            ))}
          </div>
          <Button
            icon={<DownloadOutlined />}
            disabled={!successful.length}
            onClick={() => openDownload(successful.slice(0, 200).map((item) => item.snapshot_id))}
          >
            下载已加载结果（{Math.min(successful.length, 200)}）
          </Button>
        </div>
      )}
      {rows.length > 1 && (
        <div
          className="selection-toolbar parse-batch-toolbar"
          role="region"
          aria-label="批量下载操作"
        >
          <Checkbox
            aria-label="全选解析结果"
            checked={
              filtered.filter(usable).length > 0 &&
              filtered.filter(usable).every((item) => selection.has(item.snapshot_id))
            }
            indeterminate={
              filtered.some((item) => usable(item) && selection.has(item.snapshot_id)) &&
              !filtered.filter(usable).every((item) => selection.has(item.snapshot_id))
            }
            onChange={(event) => chooseAll(event.target.checked)}
          >
            全选当前结果
          </Checkbox>
          <span>
            已选 {selected.length} 条{selection.size >= 200 && ' · 单次最多 200 条'}
          </span>
          {selection.size > 0 && (
            <Button type="text" size="small" onClick={() => setSelection(new Set())}>
              清除选择
            </Button>
          )}
          <Button
            type="primary"
            icon={<DownloadOutlined />}
            disabled={!selected.length}
            onClick={() => openDownload(selected.map((item) => item.snapshot_id))}
          >
            下载所选 {selected.length} 条
          </Button>
        </div>
      )}
      {items.isError && (
        <Alert
          type="error"
          title="结果加载失败"
          description={items.error.message}
          action={<Button onClick={() => void items.refetch()}>重试</Button>}
        />
      )}
      <div className={'parse-result-layout' + (autoSingle ? ' has-download' : '')}>
        <div className="parse-result-content">
          {autoSingle ? (
            <NotePreview key={successful[0].snapshot_id} snapshotID={successful[0].snapshot_id} />
          ) : items.isPending || (active && !rows.length) ? (
            <div className="parse-results-loading">
              <Skeleton active paragraph={{ rows: 4 }} />
              <span className="workspace-muted">正在解析，结果会出现在这里。</span>
            </div>
          ) : rows.length ? (
            filtered.length ? (
              <div className="parse-results-grid">
                {filtered.map((item) => {
                  const valid = usable(item);
                  return (
                    <article
                      className={
                        'parse-result-card' +
                        (selection.has(item.snapshot_id) ? ' is-selected' : '')
                      }
                      key={item.id}
                    >
                      <button
                        type="button"
                        className="parse-result-cover"
                        disabled={!valid}
                        aria-label={'预览笔记：' + (item.title || item.note_id)}
                        onClick={() => setFocusedID(item.snapshot_id)}
                      >
                        <NoteCover src={item.cover_url} title={item.title || item.note_id} />
                      </button>
                      {valid && (
                        <Checkbox
                          className="note-card-checkbox"
                          aria-label={'选择解析笔记：' + (item.title || item.note_id)}
                          disabled={selection.size >= 200 && !selection.has(item.snapshot_id)}
                          checked={selection.has(item.snapshot_id)}
                          onChange={(event) => choose(item, event.target.checked)}
                        />
                      )}
                      <button
                        type="button"
                        className="workspace-title-button"
                        disabled={!valid}
                        onClick={() => setFocusedID(item.snapshot_id)}
                      >
                        {item.title || item.note_id}
                      </button>
                      <div className="parse-card-author">
                        {valid ? (
                          <AuthorLink
                            userID={item.author_id}
                            name={item.author_name}
                            avatarURL={item.author_avatar}
                            accountID={item.account_id}
                          />
                        ) : (
                          <>
                            <UserAvatar url={item.author_avatar} name="未知作者" size={22} />
                            <span>{collectionItemLabels[item.state]}</span>
                          </>
                        )}
                      </div>
                      {valid && (
                        <div className="parse-card-download">
                          <span>
                            {item.raw_kind === 'video' ? '视频' : item.image_count + ' 张图片'}
                            {item.has_live_photo && ' · 实况'}
                          </span>
                          <Tooltip title="下载这条笔记">
                            <Button
                              size="small"
                              type="text"
                              icon={<DownloadOutlined />}
                              aria-label={'下载解析笔记：' + (item.title || item.note_id)}
                              onClick={() => openDownload([item.snapshot_id])}
                            />
                          </Tooltip>
                        </div>
                      )}
                      {item.failure && <p className="parse-card-error">{item.failure.message}</p>}
                      {item.skip_reason && !valid && (
                        <p className="workspace-muted">{item.skip_reason}</p>
                      )}
                    </article>
                  );
                })}
              </div>
            ) : (
              <WorkspaceEmpty
                icon={<LinkOutlined />}
                title="当前结果没有匹配内容"
                description="更换筛选，或继续加载更多结果。"
                action="查看全部结果"
                onAction={() => setFilter('all')}
              />
            )
          ) : (
            !items.isError && (
              <WorkspaceEmpty
                icon={<LinkOutlined />}
                title="暂无解析结果"
                description="检查来源和解析账号，或重新输入链接。"
              />
            )
          )}
          {items.hasNextPage && !autoSingle && (
            <div className="load-more">
              <Button loading={items.isFetchingNextPage} onClick={() => void items.fetchNextPage()}>
                加载更多结果
              </Button>
            </div>
          )}
        </div>
        {autoSingle && targets.length > 0 && (
          <DownloadPanel
            draftKey={'parse:' + jobID}
            snapshotIDs={targets.map((item) => item.snapshot_id)}
            hints={hint}
          />
        )}
      </div>
      <Drawer
        title="笔记预览"
        open={!!focus && !autoSingle}
        onClose={() => setFocusedID('')}
        size={760}
        destroyOnHidden
      >
        {focus && (
          <>
            <div className="parse-preview-navigation">
              <Tooltip title="上一条笔记">
                <Button
                  icon={<LeftOutlined />}
                  aria-label="上一条解析笔记"
                  disabled={successful.indexOf(focus) === 0}
                  onClick={() =>
                    setFocusedID(successful[successful.indexOf(focus) - 1].snapshot_id)
                  }
                />
              </Tooltip>
              <span>
                {successful.indexOf(focus) + 1} / {successful.length}
              </span>
              <Tooltip title="下一条笔记">
                <Button
                  icon={<RightOutlined />}
                  aria-label="下一条解析笔记"
                  disabled={successful.indexOf(focus) === successful.length - 1}
                  onClick={() =>
                    setFocusedID(successful[successful.indexOf(focus) + 1].snapshot_id)
                  }
                />
              </Tooltip>
              <Checkbox
                checked={selection.has(focus.snapshot_id)}
                disabled={selection.size >= 200 && !selection.has(focus.snapshot_id)}
                onChange={(event) => choose(focus, event.target.checked)}
              >
                选择这条
              </Checkbox>
              <Button
                icon={<DownloadOutlined />}
                onClick={() => {
                  openDownload([focus.snapshot_id]);
                  setFocusedID('');
                }}
              >
                下载这条
              </Button>
            </div>
            <NotePreview key={focus.snapshot_id} snapshotID={focus.snapshot_id} />
          </>
        )}
      </Drawer>
      <Drawer
        title={targets.length > 1 ? '批量下载 · ' + targets.length + ' 条笔记' : '下载笔记'}
        size={520}
        open={downloadOpen}
        onClose={() => setDownloadOpen(false)}
      >
        {downloadIDs.length > 0 && (
          <DownloadPanel draftKey={'parse:' + jobID} snapshotIDs={downloadIDs} hints={hint} />
        )}
      </Drawer>
    </section>
  );
}

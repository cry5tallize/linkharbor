import { useEffect, useMemo, useRef, useState } from 'react';
import {
  Alert,
  App,
  Button,
  Checkbox,
  Dropdown,
  Input,
  Pagination,
  Popover,
  Segmented,
  Select,
  Tabs,
  Tag,
} from 'antd';
import { SafeTooltip as Tooltip } from '@/shared/components/SafeTooltip';
import {
  AppstoreOutlined,
  CaretRightOutlined,
  CheckSquareOutlined,
  CloseOutlined,
  DownloadOutlined,
  DeleteOutlined,
  FileTextOutlined,
  FilterOutlined,
  FolderOpenOutlined,
  MoreOutlined,
  PauseOutlined,
  ReloadOutlined,
  SearchOutlined,
  StopOutlined,
  UnorderedListOutlined,
} from '@ant-design/icons';
import { keepPreviousData, useQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from 'react-router';
import {
  DownloadState,
  DownloadGroup,
  DownloadBatchAction,
  type DownloadTask,
  type DownloadSummary,
  type DownloadListInput,
} from '@/shared/contracts';
import { confirmWithWindowGuard } from '@/shared/overlay-state';
import { useDebounced } from '@/shared/hooks/use-debounced';
import { WorkspaceEmpty, WorkspaceSkeleton } from '@/shared/components/Workspace';
import { useSearchInput } from '@/shared/hooks/use-search-input';
import { usePageFilters } from '@/shared/hooks/use-page-filters';
import {
  listDownloadTasks,
  getDownloadTask,
  applyDownloadCommand,
  pauseDownload,
  resumeDownload,
  cancelDownload,
  retryDownload,
  openDownloadDirectory,
} from './api';
import { states } from './labels';
import {
  useDownloadConnection,
  useDownloadStructure,
  progressStore,
  overlayProgress,
  isActiveDownload,
  isOngoingDownload,
  isFinishedDownload,
} from './progress-store';
import { TaskDrawer } from './TaskDrawer';
import { CreateDownloadDrawer } from './CreateDrawer';
import { AppModal } from '@/shared/components/AppModal';
import { DownloadMetrics } from './DownloadMetrics';
import { scheduleDownloadRefresh } from './refresh';
import { QuickActionDialog } from './QuickActionDialog';
import { shortcuts, type Shortcut } from './quick-actions';
import { DownloadTaskCard } from './DownloadTaskCard';
import {
  taskViewState,
  readTaskSort,
  saveTaskSort,
  saveTaskView,
  taskPage,
  rememberTaskPage,
  type TaskLayout,
} from './task-view-state';

const groupNames: Record<string, DownloadGroup> = {
  all: DownloadGroup.GroupAll,
  transferring: DownloadGroup.GroupTransferring,
  waiting: DownloadGroup.GroupWaiting,
  ended: DownloadGroup.GroupEnded,
  pending: DownloadGroup.GroupPending,
  active: DownloadGroup.GroupActive,
  paused: DownloadGroup.GroupPaused,
  attention: DownloadGroup.GroupAttention,
  ongoing: DownloadGroup.GroupOngoing,
  finished: DownloadGroup.GroupFinished,
};
const groupLabels: Record<string, string> = {
  pending: '待处理',
  active: '正在传输',
  ongoing: '未结束',
  finished: '历史记录',
};
const tabs = {
  all: '全部',
  transferring: '下载中',
  waiting: '排队中',
  paused: '已暂停',
  attention: '异常',
  ended: '已结束',
} as const;
function stateTab(state: DownloadState) {
  if (state === DownloadState.Running || state === DownloadState.Resolving) return 'transferring';
  if (state === DownloadState.Queued || state === DownloadState.WaitingRetry) return 'waiting';
  if (state === DownloadState.Paused) return 'paused';
  if (state === DownloadState.Succeeded || state === DownloadState.Canceled) return 'ended';
  return 'attention';
}
const commandKinds = [
  DownloadBatchAction.ActionPause,
  DownloadBatchAction.ActionResume,
  DownloadBatchAction.ActionRetry,
];
const eligibleFor = (task: DownloadSummary, kind: DownloadBatchAction) =>
  kind === DownloadBatchAction.ActionPause
    ? isActiveDownload(task.state)
    : kind === DownloadBatchAction.ActionResume
      ? [DownloadState.Paused, DownloadState.Interrupted].includes(task.state)
      : [DownloadState.Failed, DownloadState.Partial].includes(task.state);
const commandLabel = (kind: DownloadBatchAction) =>
  kind === DownloadBatchAction.ActionPause
    ? '暂停'
    : kind === DownloadBatchAction.ActionResume
      ? '恢复'
      : '重试';
const commandIcon = (kind: DownloadBatchAction) =>
  kind === DownloadBatchAction.ActionPause ? (
    <PauseOutlined />
  ) : kind === DownloadBatchAction.ActionResume ? (
    <CaretRightOutlined />
  ) : kind === DownloadBatchAction.ActionDelete ? (
    <DeleteOutlined />
  ) : (
    <ReloadOutlined />
  );

export function TaskList() {
  const { message, modal } = App.useApp();
  const client = useQueryClient();
  const navigate = useNavigate();
  const connected = useDownloadConnection();
  useDownloadStructure();
  const { params, update } = usePageFilters();
  const stateParam = Number(params.get('state') || 0);
  const state = (
    Object.prototype.hasOwnProperty.call(states, stateParam) ? stateParam : DownloadState.Unknown
  ) as DownloadState;
  const groupName = params.get('group') || 'all';
  const group = groupNames[groupName] ?? DownloadGroup.GroupAll;
  const tab = state
    ? stateTab(state)
    : Object.prototype.hasOwnProperty.call(tabs, groupName)
      ? (groupName as keyof typeof tabs)
      : 'all';
  const [menuID, setMenuID] = useState<string>();
  const [sort, setSort] = useState<string>(readTaskSort);
  const [quick, setQuick] = useState<{ shortcut: Shortcut; input: DownloadListInput }>();
  const [selecting, setSelecting] = useState(() => taskViewState('downloads').selecting);
  const [selectedIDs, setSelectedIDs] = useState(
    () => new Map(taskViewState('downloads').selected),
  );
  const [lastLayout, setLastLayout] = useState(() => taskViewState('downloads').layout);
  const layout = ['list', 'grid'].includes(params.get('view') || '')
    ? (params.get('view') as TaskLayout)
    : lastLayout;
  const noteID = params.get('note') || '';
  const authorID = params.get('author') || '';
  const search = params.get('q') || '';
  const searchInput = useSearchInput(search, (q) => update({ q: q || undefined }));
  const settledSearch = useDebounced(search.trim());
  const batchID = params.get('batch') || '';
  const period = ['7', '30'].includes(params.get('period') || '') ? params.get('period')! : 'all';
  const periodDays = period === '7' ? 7 : period === '30' ? 30 : 0;
  const rangeStart = new Date();
  rangeStart.setHours(0, 0, 0, 0);
  if (periodDays) rangeStart.setDate(rangeStart.getDate() - (periodDays - 1));
  const cutoff = params.get('since')
    ? Math.max(0, Number(params.get('since')) || 0)
    : periodDays
      ? rangeStart.getTime()
      : 0;
  const until = Math.max(0, Number(params.get('until')) || 0);
  const [redownload, setRedownload] = useState<DownloadTask | null>(null);
  const loadOriginal = useMutation({
    mutationFn: (id: string) =>
      client.fetchQuery({
        queryKey: ['download-task', id],
        queryFn: ({ signal }) => getDownloadTask(id, signal),
        staleTime: 0,
        retry: false,
      }),
    onError: (error: Error) => void message.error('无法加载原下载配置：' + error.message),
  });
  const [pendingActions, setPendingActions] = useState(new Set<string>());
  const [pendingDirectories, setPendingDirectories] = useState(new Set<string>());
  const [deleteIDs, setDeleteIDs] = useState<string[]>([]);
  const [deleteFiles, setDeleteFiles] = useState(false);
  const forgetRecords = (deleted: string[]) => {
    progressStore.remove(deleted);
    setSelectedIDs((old) => new Map([...old].filter(([id]) => !deleted.includes(id))));
    for (const id of deleted) {
      client.removeQueries({ queryKey: ['download-task', id] });
      client.removeQueries({ queryKey: ['download-items', id] });
      client.removeQueries({ queryKey: ['download-preview-result', id] });
    }
    if (deleted.includes(params.get('task') || '')) update({ task: undefined, file: undefined });
  };
  const remove = useMutation({
    mutationFn: ({ ids, files }: { ids: string[]; files: boolean }) =>
      applyDownloadCommand({
        request_id: crypto.randomUUID(),
        action: DownloadBatchAction.ActionDelete,
        task_ids: ids,
        delete_files: files,
      }),
    onSuccess: (result) => {
      const deleted = (result.items || []).filter((item) => !item.error).map((item) => item.id);
      forgetRecords(deleted);
      void client.invalidateQueries({ queryKey: ['downloads'] });
      void client.invalidateQueries({ queryKey: ['workspace'] });
      void client.invalidateQueries({ queryKey: ['notes'] });
      void client.invalidateQueries({ queryKey: ['library'] });
      const kept = (result.items || []).reduce((n, item) => n + (item.retained_files || 0), 0);
      if (deleted.length)
        void message.success(
          '已删除 ' +
            deleted.length +
            ' 条记录' +
            (kept ? '，' + kept + ' 个共用或预先存在的文件已保留' : ''),
        );
      setDeleteIDs([]);
    },
    onError: (error: Error) => void message.error(error.message),
    retry: false,
  });
  const askDelete = (ids: string[]) => {
    setDeleteFiles(false);
    setDeleteIDs(ids);
  };
  const [pageSize, setPageSize] = useState(() => taskViewState('downloads').pageSize);
  const scopeFor = (size: number, targetGroup = group, targetState = state) =>
    JSON.stringify([
      targetState,
      noteID,
      settledSearch,
      cutoff,
      batchID,
      targetGroup,
      until,
      authorID,
      size,
      sort,
    ]);
  const scope = scopeFor(pageSize);
  const [pageChoice, setPageChoice] = useState<{ scope: string; page: number; fresh?: boolean }>(
    () => ({ scope, page: taskPage(scope) }),
  );
  const currentPage = pageChoice.scope === scope ? pageChoice.page : taskPage(scope);
  const activeScope = useRef(scope);
  const pageRoot = useRef<HTMLDivElement>(null);
  useEffect(() => {
    activeScope.current = scope;
  }, [scope]);
  const input: DownloadListInput = {
    sort,
    limit: pageSize,
    page: currentPage,
    before_at_ms: 0,
    before_id: '',
    state,
    group,
    note_id: noteID,
    author_id: authorID,
    search: settledSearch,
    since_ms: cutoff,
    until_ms: until,
    batch_id: batchID,
  };
  const query = useQuery({
    queryKey: ['downloads', scope, currentPage],
    placeholderData: keepPreviousData,
    staleTime: pageChoice.scope === scope && pageChoice.fresh ? 0 : 30000,
    queryFn: ({ signal }) => listDownloadTasks(input, signal),
    refetchInterval: connected
      ? false
      : (q) => (q.state.data?.items?.some((task) => isActiveDownload(task.state)) ? 2000 : false),
  });
  const totalPages = Math.max(1, Math.ceil((query.data?.total || 0) / pageSize));
  // A live refresh can remove the last page while the user is viewing it.
  if (query.data && !query.isPlaceholderData && !query.isError && currentPage > totalPages) {
    rememberTaskPage(scope, totalPages);
    setPageChoice({ scope, page: totalPages, fresh: true });
  }
  const pager = useMutation({
    mutationFn: (target: {
      scope: string;
      fromScope: string;
      page: number;
      size: number;
      input: DownloadListInput;
    }) =>
      client.fetchQuery({
        queryKey: ['downloads', target.scope, target.page],
        queryFn: ({ signal }) => listDownloadTasks(target.input, signal),
        staleTime: 30000,
        retry: false,
      }),
    onSuccess: (_result, target) => {
      if (activeScope.current !== target.fromScope) return;
      rememberTaskPage(target.scope, target.page);
      setPageSize(target.size);
      setPageChoice({ scope: target.scope, page: target.page });
      const content = pageRoot.current?.querySelector<HTMLElement>('.download-task-content');
      if (content) content.scrollTop = 0;
    },
    retry: false,
  });
  const changePage = (number: number, size: number) => {
    const nextPage = size === pageSize ? number : 1;
    if (nextPage === currentPage && size === pageSize) return;
    pager.mutate({
      scope: scopeFor(size),
      fromScope: scope,
      page: nextPage,
      size,
      input: { ...input, limit: size, page: nextPage },
    });
  };
  const refresh = () => {
    scheduleDownloadRefresh(client);
  };
  const selectionSnapshots = useMemo(() => {
    if (!query.data || query.isPlaceholderData) return selectedIDs;
    const current = new Map((query.data.items ?? []).map((task) => [task.id, task]));
    return new Map([...selectedIDs].map(([id, task]) => [id, current.get(id) ?? task]));
  }, [query.data, query.isPlaceholderData, selectedIDs]);
  useEffect(
    () => saveTaskView('downloads', selecting, selectionSnapshots, layout, pageSize),
    [selecting, selectionSnapshots, layout, pageSize],
  );
  const batch = useMutation({
    mutationFn: ({
      action,
      ids,
      requestID,
    }: {
      action: DownloadBatchAction;
      ids: string[];
      requestID: string;
    }) => applyDownloadCommand({ request_id: requestID, action, task_ids: ids }),
    onSuccess: (result) => {
      setSelectedIDs((previous) => {
        const next = new Map(previous);
        for (const item of result.items || []) if (!item.error) next.delete(item.id);
        return next;
      });
      refresh();
      const succeeded = (result.items || []).filter((item) => !item.error).length;
      if (succeeded) void message.success(succeeded + ' 条任务操作完成');
    },
    onError: (error: Error) => void message.error(error.message),
    retry: false,
  });
  const action = useMutation({
    onMutate: ({ id }: { id: string; kind: 'pause' | 'resume' | 'cancel' | 'retry' }) =>
      setPendingActions((previous) => new Set(previous).add(id)),
    onSettled: (_data, _error, { id }) =>
      setPendingActions((previous) => {
        const next = new Set(previous);
        next.delete(id);
        return next;
      }),
    mutationFn: ({ id, kind }: { id: string; kind: 'pause' | 'resume' | 'cancel' | 'retry' }) =>
      ({
        pause: pauseDownload,
        resume: resumeDownload,
        cancel: cancelDownload,
        retry: retryDownload,
      })[kind](id),
    onSuccess: refresh,
    onError: (error: Error) => void message.error(error.message),
  });
  const open = useMutation({
    onMutate: (id: string) => setPendingDirectories((previous) => new Set(previous).add(id)),
    onSettled: (_data, _error, id) =>
      setPendingDirectories((previous) => {
        const next = new Set(previous);
        next.delete(id);
        return next;
      }),
    mutationFn: openDownloadDirectory,
    onError: (error: Error) => void message.error(error.message),
  });
  const rows =
    query.data?.items?.map((task) => overlayProgress(task, progressStore.snapshot().tasks)) ?? [];
  const matching = rows.filter((task) => {
    if (query.isPlaceholderData) return true;
    if (state !== DownloadState.Unknown) return task.state === state;
    if (group === DownloadGroup.GroupAll) return true;
    if (Object.prototype.hasOwnProperty.call(tabs, groupName))
      return stateTab(task.state) === groupName;
    if (group === DownloadGroup.GroupFinished) return isFinishedDownload(task.state);
    if (group === DownloadGroup.GroupOngoing) return isOngoingDownload(task.state);
    if (group === DownloadGroup.GroupActive) return isActiveDownload(task.state);
    if (group === DownloadGroup.GroupPaused) return task.state === DownloadState.Paused;
    const attention = [
      DownloadState.Failed,
      DownloadState.Partial,
      DownloadState.Interrupted,
    ].includes(task.state);
    return group === DownloadGroup.GroupAttention
      ? attention
      : attention || isActiveDownload(task.state) || task.state === DownloadState.Paused;
  });
  // Keep visible targets stable during an interaction, but always use live task data.
  const [locked, setLocked] = useState<{ key: string; ranks: Map<string, number> }>();
  const lockKey = scope + ':' + currentPage;
  const hold = selecting || matching.some((task) => task.id === menuID);
  if (hold && !query.isPlaceholderData && matching.length && locked?.key !== lockKey) {
    setLocked({ key: lockKey, ranks: new Map(matching.map((task, i) => [task.id, i])) });
  } else if (!hold && locked) setLocked(undefined);
  const filtered =
    hold && locked?.key === lockKey
      ? matching.sort(
          (a, b) =>
            (locked.ranks.get(a.id) ?? locked.ranks.size) -
            (locked.ranks.get(b.id) ?? locked.ranks.size),
        )
      : matching;
  const selectable = filtered.filter((task) => !pendingActions.has(task.id));
  const selectedVisible = selectable.filter((task) => selectedIDs.has(task.id)).length;
  const hiddenSelection = [...selectedIDs.keys()].filter(
    (id) => !filtered.some((task) => task.id === id),
  ).length;
  const featuredID = filtered[0]?.state === DownloadState.Running ? filtered[0].id : undefined;
  const renderTask = (task: DownloadSummary) => {
    const failed = [DownloadState.Failed, DownloadState.Partial].includes(task.state);
    const pausable = isActiveDownload(task.state);
    const resumable = [DownloadState.Paused, DownloadState.Interrupted].includes(task.state);
    const cancellable = pausable || resumable;
    const busy =
      pendingActions.has(task.id) ||
      (remove.isPending && !!remove.variables?.ids.includes(task.id)) ||
      query.isPlaceholderData ||
      (batch.isPending && !!batch.variables?.ids.includes(task.id));
    return (
      <DownloadTaskCard
        key={task.id}
        task={task}
        featured={layout === 'grid' && task.id === featuredID}
        selected={selecting && selectedIDs.has(task.id)}
        onOpen={(fileID) => update({ task: task.id, file: fileID })}
        selection={
          selecting && (
            <Checkbox
              aria-label={'选择下载任务：' + (task.title || task.note_id)}
              checked={selectedIDs.has(task.id)}
              disabled={busy || (selectedIDs.size >= 200 && !selectedIDs.has(task.id))}
              onChange={(event) =>
                setSelectedIDs((previous) => {
                  const next = new Map(previous);
                  if (event.target.checked) next.set(task.id, task);
                  else next.delete(task.id);
                  return next;
                })
              }
            />
          )
        }
        actions={
          <>
            {pausable ? (
              <Button
                size="small"
                icon={<PauseOutlined />}
                disabled={busy}
                loading={busy}
                onClick={() => action.mutate({ id: task.id, kind: 'pause' })}
              >
                暂停
              </Button>
            ) : resumable ? (
              <Button
                size="small"
                type="primary"
                icon={<CaretRightOutlined />}
                disabled={busy}
                loading={busy}
                onClick={() => action.mutate({ id: task.id, kind: 'resume' })}
              >
                恢复
              </Button>
            ) : failed ? (
              <Button
                size="small"
                icon={<ReloadOutlined />}
                disabled={busy}
                loading={busy}
                onClick={() => action.mutate({ id: task.id, kind: 'retry' })}
              >
                重试
              </Button>
            ) : (
              <Tooltip title="打开文件夹">
                <Button
                  type="text"
                  size="small"
                  icon={<FolderOpenOutlined />}
                  aria-label={'打开笔记目录：' + (task.title || task.note_id)}
                  loading={pendingDirectories.has(task.id)}
                  disabled={pendingDirectories.has(task.id)}
                  onClick={() => open.mutate(task.id)}
                >
                  打开目录
                </Button>
              </Tooltip>
            )}
            <Dropdown
              onOpenChange={(open) => setMenuID(open ? task.id : undefined)}
              trigger={['click']}
              menu={{
                items: [
                  { key: 'detail', label: '查看详情', icon: <FileTextOutlined /> },
                  { key: 'note', label: '查看笔记', icon: <FileTextOutlined /> },
                  ...(isFinishedDownload(task.state)
                    ? [
                        {
                          key: 'redownload',
                          label: loadOriginal.isPending ? '读取配置中…' : '重新下载',
                          icon: <DownloadOutlined />,
                          disabled: loadOriginal.isPending,
                        },
                      ]
                    : []),
                  ...(isFinishedDownload(task.state)
                    ? [
                        {
                          key: 'delete',
                          label: '删除下载记录',
                          icon: <DeleteOutlined />,
                          danger: true,
                          disabled: busy,
                        },
                      ]
                    : []),
                  ...(cancellable
                    ? [
                        { type: 'divider' as const },
                        {
                          key: 'cancel',
                          label: '取消下载',
                          icon: <StopOutlined />,
                          danger: true,
                          disabled: busy,
                        },
                      ]
                    : []),
                ],
                onClick: ({ key }) => {
                  if (key === 'detail') update({ task: task.id, file: undefined });
                  if (key === 'note')
                    void navigate('/notes/' + task.note_id + '?snapshot=' + task.snapshot_id);
                  if (key === 'redownload')
                    loadOriginal.mutate(task.id, { onSuccess: setRedownload });
                  if (key === 'delete') askDelete([task.id]);
                  if (key === 'cancel')
                    confirmWithWindowGuard(modal, {
                      title: '取消这条笔记的下载？',
                      content: '已下载的文件会保留。',
                      okText: '取消下载',
                      okButtonProps: { danger: true },
                      cancelText: '继续下载',
                      onOk: () => action.mutateAsync({ id: task.id, kind: 'cancel' }),
                    });
                },
              }}
            >
              <Button
                type="text"
                size="small"
                icon={<MoreOutlined />}
                aria-label={'更多操作：' + (task.title || task.note_id)}
              />
            </Dropdown>
          </>
        }
      />
    );
  };
  const legacyGroup = Object.prototype.hasOwnProperty.call(groupLabels, groupName);
  const scoped = !!(noteID || search || batchID || authorID || cutoff || until);
  const hasFilters = state !== DownloadState.Unknown || scoped;
  const extraFilters = hasFilters || legacyGroup;
  const clearFilters = () =>
    update({
      state: undefined,
      note: undefined,
      q: undefined,
      period: undefined,
      batch: undefined,
      group: undefined,
      author: undefined,
      since: undefined,
      until: undefined,
    });
  const counts = query.isPlaceholderData ? undefined : query.data?.facets;
  const interrupted = counts ? Math.max(0, counts.ongoing - counts.active - counts.paused) : 0;
  const available = shortcuts.filter(({ action, states: eligible }) => {
    if (!counts || !query.data?.total) return false;
    if (state) return eligible.includes(state);
    if (action === DownloadBatchAction.ActionDelete) return tab === 'ended';
    if (action === DownloadBatchAction.ActionPause)
      return (
        counts.active &&
        ['all', 'transferring', 'waiting'].includes(tab) &&
        groupName !== 'finished'
      );
    if (action === DownloadBatchAction.ActionRetry)
      return (
        counts.attention > interrupted &&
        ['all', 'attention'].includes(tab) &&
        !['active', 'ongoing'].includes(groupName)
      );
    return (
      tab === 'paused' ||
      (tab === 'attention'
        ? interrupted
        : tab === 'all' &&
          !['active', 'finished'].includes(groupName) &&
          counts.paused + interrupted)
    );
  });
  const switchTab = (value: string) => {
    update({ group: value === 'all' ? undefined : value, state: undefined });
    const content = pageRoot.current?.querySelector<HTMLElement>('.download-task-content');
    if (content) content.scrollTop = 0;
  };
  const emptyTitles = {
    all: '还没有下载任务',
    transferring: '当前没有正在下载的任务',
    waiting: '下载队列已空',
    paused: '没有暂停的任务',
    attention: '没有需要处理的异常',
    ended: '暂无已结束的任务',
  };
  return (
    <div ref={pageRoot} className="page workspace-page calm-page downloads-page">
      <div className="download-controls">
        <div className="content-toolbar task-content-toolbar">
          {!selecting && available.length > 0 && (
            <div className="download-shortcuts" role="group" aria-label="下载快捷操作">
              {available.map((shortcut) => (
                <Button
                  key={shortcut.action}
                  icon={commandIcon(shortcut.action)}
                  className={
                    shortcut.action === DownloadBatchAction.ActionResume ? 'is-resume' : ''
                  }
                  danger={shortcut.action === DownloadBatchAction.ActionDelete}
                  disabled={search.trim() !== settledSearch || query.isError || pager.isPending}
                  onClick={() => setQuick({ shortcut, input })}
                >
                  {shortcut.label}
                </Button>
              ))}
            </div>
          )}
          <div className="content-toolbar-actions">
            <Segmented
              className="download-view-switch"
              aria-label="下载任务视图"
              value={layout}
              options={[
                {
                  value: 'list',
                  label: (
                    <>
                      <UnorderedListOutlined aria-hidden="true" />
                      <span className="sr-only">列表视图</span>
                    </>
                  ),
                  tooltip: '列表视图',
                },
                {
                  value: 'grid',
                  label: (
                    <>
                      <AppstoreOutlined aria-hidden="true" />
                      <span className="sr-only">网格视图</span>
                    </>
                  ),
                  tooltip: '网格视图',
                },
              ]}
              onChange={(value) => {
                setLastLayout(value as TaskLayout);
                update({ view: value });
              }}
            />
            <Button
              className={'download-select-toggle' + (selecting ? ' is-selecting' : '')}
              type={selecting ? 'primary' : 'default'}
              icon={selecting ? <CloseOutlined /> : <CheckSquareOutlined />}
              aria-label="批量操作下载任务"
              aria-pressed={selecting}
              disabled={batch.isPending || remove.isPending}
              onClick={() => {
                setSelecting(!selecting);
                if (selecting) setSelectedIDs(new Map());
              }}
            >
              {selecting ? '取消选择' : '选择任务'}
              {selecting && selectedIDs.size > 0 && (
                <span className="download-selection-count">{selectedIDs.size}</span>
              )}
            </Button>
            <Tooltip title="刷新">
              <Button
                type="text"
                icon={<ReloadOutlined />}
                aria-label="刷新下载记录"
                loading={query.isFetching && !query.isPending}
                disabled={pager.isPending}
                onClick={() => void client.invalidateQueries({ queryKey: ['downloads', scope] })}
              />
            </Tooltip>
          </div>
        </div>
        {selecting && (
          <div className="selection-toolbar" aria-label="批量任务操作">
            <Checkbox
              aria-label="选择本页任务"
              checked={selectable.length > 0 && selectedVisible === selectable.length}
              indeterminate={selectedVisible > 0 && selectedVisible < selectable.length}
              disabled={
                !selectable.length || batch.isPending || remove.isPending || query.isPlaceholderData
              }
              onChange={(event) =>
                setSelectedIDs((previous) => {
                  const next = new Map(previous);
                  for (const task of selectable) {
                    if (!event.target.checked) next.delete(task.id);
                    else if (next.size < 200) next.set(task.id, task);
                  }
                  return next;
                })
              }
            >
              本页
            </Checkbox>
            <span>已选 {selectedIDs.size} / 200</span>
            {hiddenSelection > 0 && <small>{hiddenSelection} 条不在当前列表</small>}
            {commandKinds.map((kind) => {
              const eligible = [...selectionSnapshots.values()]
                .map((task) => overlayProgress(task, progressStore.snapshot().tasks))
                .filter((task) => !pendingActions.has(task.id) && eligibleFor(task, kind));
              return (
                <Button
                  key={kind}
                  icon={commandIcon(kind)}
                  disabled={
                    !eligible.length ||
                    batch.isPending ||
                    remove.isPending ||
                    query.isPlaceholderData
                  }
                  loading={batch.isPending && batch.variables?.action === kind}
                  onClick={() =>
                    batch.mutate({
                      action: kind,
                      ids: eligible.map((task) => task.id),
                      requestID: crypto.randomUUID(),
                    })
                  }
                >
                  {commandLabel(kind)} {eligible.length} 条
                </Button>
              );
            })}
            <Button
              danger
              icon={<DeleteOutlined />}
              disabled={
                remove.isPending ||
                batch.isPending ||
                query.isPlaceholderData ||
                ![...selectionSnapshots.values()].some((task) =>
                  isFinishedDownload(overlayProgress(task, progressStore.snapshot().tasks).state),
                )
              }
              onClick={() =>
                askDelete(
                  [...selectionSnapshots.values()]
                    .filter((task) =>
                      isFinishedDownload(
                        overlayProgress(task, progressStore.snapshot().tasks).state,
                      ),
                    )
                    .map((task) => task.id),
                )
              }
            >
              删除{' '}
              {
                [...selectionSnapshots.values()].filter((task) =>
                  isFinishedDownload(overlayProgress(task, progressStore.snapshot().tasks).state),
                ).length
              }{' '}
              条记录
            </Button>
            <Button
              type="text"
              icon={<CloseOutlined />}
              disabled={!selectedIDs.size || batch.isPending || remove.isPending}
              onClick={() => setSelectedIDs(new Map())}
            >
              清空选择
            </Button>
          </div>
        )}
        <div className="calm-toolbar">
          <Tabs
            className="download-state-tabs"
            activeKey={tab}
            onChange={switchTab}
            tabBarGutter={18}
            items={(Object.keys(tabs) as (keyof typeof tabs)[]).map((key) => ({
              key,
              label: (
                <>
                  {tabs[key]}
                  {counts && (
                    <span
                      className="download-tab-count"
                      style={
                        key === 'attention' && counts.attention
                          ? { color: 'var(--ws-danger)' }
                          : undefined
                      }
                    >
                      {counts[key]}
                    </span>
                  )}
                </>
              ),
            }))}
          />
          <div className="calm-toolbar-tools">
            <Select
              aria-label="任务排序"
              value={sort}
              onChange={(value) => {
                setSort(value);
                saveTaskSort(value);
              }}
              options={[
                { value: 'smart', label: '智能排序' },
                { value: 'newest', label: '最新添加' },
                { value: 'oldest', label: '最早添加' },
              ]}
            />
            <Input
              className="calm-search"
              prefix={<SearchOutlined />}
              placeholder="搜索标题或作者"
              aria-label="搜索下载记录"
              allowClear
              {...searchInput}
            />
            <Popover
              trigger="click"
              placement="bottomRight"
              title="更多筛选"
              content={
                <div className="advanced-filters">
                  <label>
                    状态
                    <Select
                      aria-label="更多下载状态"
                      value={state}
                      onChange={(value) =>
                        update({
                          state: value ? String(value) : undefined,
                          ...(value ? { group: stateTab(value) } : {}),
                        })
                      }
                      options={[
                        { value: DownloadState.Unknown, label: '全部状态' },
                        ...Object.entries(states)
                          .filter(([key]) => Number(key) > 0)
                          .map(([key, value]) => ({ value: Number(key), label: value.label })),
                      ]}
                    />
                  </label>
                  <label>
                    时间
                    <Select
                      aria-label="下载时间范围"
                      value={period}
                      onChange={(value) =>
                        update({
                          period: value === 'all' ? undefined : value,
                          since: undefined,
                          until: undefined,
                        })
                      }
                      options={[
                        { value: 'all', label: '全部时间' },
                        { value: '7', label: '最近7天' },
                        { value: '30', label: '最近30天' },
                      ]}
                    />
                  </label>
                  <label>
                    笔记 ID
                    <Input.Search
                      key={noteID}
                      defaultValue={noteID}
                      placeholder="查询所有记录中的笔记"
                      aria-label="按笔记 ID 查询全部下载记录"
                      allowClear
                      onSearch={(value) => update({ note: value.trim() || undefined })}
                    />
                  </label>
                  {extraFilters && <Button onClick={clearFilters}>清除筛选</Button>}
                </div>
              }
            >
              <Tooltip title="更多筛选">
                <Button
                  className={extraFilters ? 'filter-button is-active' : 'filter-button'}
                  icon={<FilterOutlined />}
                  aria-label="更多筛选"
                />
              </Tooltip>
            </Popover>
          </div>
        </div>
        {extraFilters && (
          <div className="active-filter-line">
            {legacyGroup && state === DownloadState.Unknown && (
              <Tag closable onClose={() => update({ group: undefined })}>
                范围：{groupLabels[groupName]}
              </Tag>
            )}
            {batchID && (
              <Tag closable onClose={() => update({ batch: undefined })}>
                本次批量下载
              </Tag>
            )}
            {noteID && (
              <Tag closable onClose={() => update({ note: undefined })}>
                笔记 {noteID}
              </Tag>
            )}
            {state !== DownloadState.Unknown && (
              <Tag closable onClose={() => update({ state: undefined })}>
                {states[state].label}
              </Tag>
            )}
            {authorID && (
              <Tag closable onClose={() => update({ author: undefined })}>
                作者 {authorID}
              </Tag>
            )}
            {(params.get('since') || params.get('until')) && (
              <Tag closable onClose={() => update({ since: undefined, until: undefined })}>
                时间 {cutoff ? new Date(cutoff).toLocaleDateString('zh-CN') : '不限'} 至{' '}
                {until ? new Date(until - 1).toLocaleDateString('zh-CN') : '现在'}
              </Tag>
            )}
            {periodDays > 0 && (
              <Tag closable onClose={() => update({ period: undefined })}>
                最近 {periodDays} 天
              </Tag>
            )}
          </div>
        )}
      </div>
      <div className="download-task-content" role="region" aria-label="下载任务内容">
        {!!remove.data?.items?.some((item) => item.error) && (
          <Alert
            className="workspace-alert"
            type="warning"
            title="部分记录未能删除，已保留供重试"
            description={remove.data.items
              .filter((item) => item.error)
              .slice(0, 5)
              .map((item) => item.id + '：' + item.error)
              .join('；')}
          />
        )}
        {!!batch.data?.items?.some((item) => item.error) && (
          <Alert
            className="workspace-alert"
            type="warning"
            showIcon
            title="部分任务操作未完成，已保留选择"
            description={batch.data.items
              .filter((item) => item.error)
              .slice(0, 5)
              .map(
                (item) => (selectionSnapshots.get(item.id)?.title || item.id) + '：' + item.error,
              )
              .join('；')}
          />
        )}
        {query.isPlaceholderData && (
          <span className="download-filter-updating" role="status">
            正在更新记录…
          </span>
        )}
        {query.isError && (
          <Alert
            className="workspace-alert"
            type="error"
            title="加载失败"
            description={query.error.message}
            showIcon
            action={<Button onClick={() => void query.refetch()}>重试</Button>}
          />
        )}
        {pager.isPending && pager.variables?.fromScope === scope && (
          <span className="download-filter-updating" role="status">
            正在加载第 {pager.variables.page} 页…
          </span>
        )}
        {pager.isError && pager.variables?.fromScope === scope && (
          <Alert
            className="workspace-alert"
            type="error"
            showIcon
            title="翻页失败，保留当前页"
            description={pager.error.message}
            action={
              <Button icon={<ReloadOutlined />} onClick={() => pager.mutate(pager.variables!)}>
                重试翻页
              </Button>
            }
          />
        )}
        {query.isPending ? (
          <WorkspaceSkeleton />
        ) : filtered.length ? (
          <div className={'download-task-' + layout + (selecting ? ' is-selecting' : '')}>
            {filtered.map(renderTask)}
          </div>
        ) : (
          !query.isError && (
            <WorkspaceEmpty
              icon={<DownloadOutlined />}
              title={
                groupName === 'finished' && !hasFilters
                  ? '暂无已结束的任务'
                  : extraFilters
                    ? '没有找到匹配的记录'
                    : emptyTitles[tab]
              }
              description={
                extraFilters
                  ? '换个关键词或清除筛选试试。'
                  : tab === 'all'
                    ? '从笔记库选择你想保存的内容。'
                    : tab === 'attention'
                      ? '失败、部分完成或中断的任务会显示在这里。'
                      : tab === 'ended'
                        ? '完成或取消的下载会显示在这里。'
                        : '可以在全部任务中查看其他记录。'
              }
              action={extraFilters ? '清除筛选' : tab === 'all' ? '前往笔记库' : '查看全部任务'}
              onAction={() =>
                extraFilters
                  ? clearFilters()
                  : tab === 'all'
                    ? void navigate('/notes')
                    : update({ group: undefined, state: undefined })
              }
            />
          )
        )}
      </div>
      <footer className="download-status-bar">
        <DownloadMetrics
          hidden={!!params.get('task') || !!redownload}
          counts={counts}
          filtered={scoped}
          onFilter={switchTab}
        />
        {!!query.data && query.data.total > 0 && (
          <nav className="download-pagination" aria-label="下载任务分页">
            {currentPage > 1 && !!counts?.transferring && (
              <Button
                type="link"
                disabled={pager.isPending}
                onClick={() => {
                  const target = scopeFor(
                    pageSize,
                    DownloadGroup.GroupTransferring,
                    DownloadState.Unknown,
                  );
                  rememberTaskPage(target, 1);
                  setPageChoice({ scope: target, page: 1, fresh: true });
                  switchTab('transferring');
                }}
              >
                返回下载中
              </Button>
            )}
            <Pagination
              current={currentPage}
              total={query.data.total}
              pageSize={pageSize}
              pageSizeOptions={[20, 50, 100]}
              showSizeChanger={{ 'aria-label': '每页任务数' }}
              showLessItems
              responsive
              disabled={pager.isPending || query.isFetching || query.isPlaceholderData}
              onChange={changePage}
              itemRender={(page, type, original) =>
                type === 'page' ? (
                  <button
                    type="button"
                    tabIndex={-1}
                    className="download-page-button"
                    aria-label={'第 ' + page + ' 页'}
                    aria-current={page === currentPage ? 'page' : undefined}
                  >
                    {page}
                  </button>
                ) : (
                  original
                )
              }
            />
          </nav>
        )}
      </footer>
      {quick && (
        <QuickActionDialog
          shortcut={quick.shortcut}
          input={quick.input}
          scopeLabel={[
            state ? states[state].label : groupLabels[groupName] || tabs[tab],
            settledSearch && '搜索“' + settledSearch + '”',
            noteID && '当前笔记',
            authorID && '当前作者',
            batchID && '当前批次',
            (cutoff || until) && '所选时间段',
          ]
            .filter(Boolean)
            .join(' · ')}
          onClose={() => setQuick(undefined)}
          onSuccess={(ids) => {
            if (quick.shortcut.action === DownloadBatchAction.ActionDelete) forgetRecords(ids);
          }}
          onRefresh={() => {
            refresh();
            if (quick.shortcut.action === DownloadBatchAction.ActionDelete) {
              void client.invalidateQueries({ queryKey: ['notes'] });
              void client.invalidateQueries({ queryKey: ['library'] });
            }
          }}
        />
      )}
      <AppModal
        title={'删除 ' + deleteIDs.length + ' 条下载记录？'}
        open={deleteIDs.length > 0}
        okText={deleteFiles ? '删除记录和文件' : '仅删除记录'}
        okButtonProps={{ danger: true }}
        confirmLoading={remove.isPending}
        cancelButtonProps={{ disabled: remove.isPending }}
        closable={!remove.isPending}
        mask={{ closable: !remove.isPending }}
        onCancel={() => {
          if (!remove.isPending) setDeleteIDs([]);
        }}
        onOk={() => remove.mutate({ ids: [...deleteIDs], files: deleteFiles })}
        destroyOnHidden
      >
        <p>仅删除已结束的下载记录，笔记库不受影响。</p>
        <Checkbox
          aria-label="同时删除已下载文件"
          checked={deleteFiles}
          disabled={remove.isPending}
          onChange={(event) => setDeleteFiles(event.target.checked)}
        >
          同时删除已下载文件
        </Checkbox>
        <p className="workspace-muted">不勾选则保留文件；共用或预先存在的文件会保留。</p>
      </AppModal>
      <TaskDrawer
        id={params.get('task')}
        fileID={params.get('file') || undefined}
        onClose={() => update({ task: undefined, file: undefined })}
      />
      {redownload && (
        <CreateDownloadDrawer
          open
          onClose={() => setRedownload(null)}
          snapshotID={redownload.snapshot_id}
          title={redownload.title}
          initialConfig={redownload.config}
          force
        />
      )}
    </div>
  );
}

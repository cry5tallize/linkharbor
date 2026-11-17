import { useEffect, useState } from 'react';
import { Alert, App, Button, Checkbox, Dropdown, Input, Select } from 'antd';
import { SafeTooltip as Tooltip } from '@/shared/components/SafeTooltip';
import {
  AppstoreOutlined,
  CheckSquareOutlined,
  DownloadOutlined,
  FileImageOutlined,
  MoreOutlined,
  PlayCircleOutlined,
  ReloadOutlined,
  SearchOutlined,
  TableOutlined,
  CloseOutlined,
  LeftOutlined,
  RightOutlined,
  DeleteOutlined,
  ClearOutlined,
} from '@ant-design/icons';
import { useInfiniteQuery, useMutation, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from 'react-router';
import {
  NoteKind,
  LibrarySort,
  LibraryLiveFilter,
  type NoteSummary,
  type NoteListInput,
} from '@/shared/contracts';
import { FilterTabs, WorkspaceEmpty, WorkspaceSkeleton } from '@/shared/components/Workspace';
import { platformShortLabels } from '@/shared/contracts/labels';
import { NoteCover } from '@/shared/components/NoteCover';
import { AuthorLink } from '@/shared/components/AuthorLink';
import { usePageFilters } from '@/shared/hooks/use-page-filters';
import { listNotes, resolveNoteSummaries } from './api';
import { useDebounced } from '@/shared/hooks/use-debounced';
import { libraryState, rememberLibrary, rememberLibraryPage } from './library-state';
import { noteKindLabel, formatTime } from './labels';
import { CreateDownloadDrawer } from '@/features/downloads/CreateDrawer';
import { AppModal } from '@/shared/components/AppModal';
import { NoteContent } from './NoteContent';
import { ensureNoteCovers, clearNoteCovers, removeNotes, reparseNotes } from '@/shared/bridge';
import { confirmWithWindowGuard } from '@/shared/overlay-state';
const emptyNotes: NoteSummary[] = [];

export function Component() {
  const { message, modal } = App.useApp();
  const navigate = useNavigate();
  const client = useQueryClient();
  const { params, update } = usePageFilters();
  const search = params.get('q') || '';
  const kind = ['image', 'video', 'live'].includes(params.get('kind') || '')
    ? params.get('kind')!
    : 'all';
  const view = params.get('view') === 'list' ? 'list' : 'grid';
  const hideDownloaded = params.get('undownloaded') === '1';
  const [selecting, setSelecting] = useState(libraryState.selecting);
  const [selection, setSelection] = useState(() => new Map(libraryState.selection));
  useEffect(() => rememberLibrary(selecting, selection), [selecting, selection]);
  const [batchOpen, setBatchOpen] = useState(false);
  const [downloadNote, setDownloadNote] = useState<NoteSummary | null>(null);
  const [batchTargets, setBatchTargets] = useState<string[]>([]);
  const [detail, setDetail] = useState<NoteSummary | null>(null);
  const [coverVersion, setCoverVersion] = useState(0);
  const settledSearch = useDebounced(search.trim());
  const sort =
    params.get('sort') === 'published' ? LibrarySort.SortPublished : LibrarySort.SortFetched;
  const input: NoteListInput = {
    exclude_downloaded: hideDownloaded,
    limit: 50,
    before_at_ms: 0,
    before_id: '',
    search: settledSearch,
    author_id: params.get('author') || '',
    kind:
      kind === 'image'
        ? NoteKind.KindImage
        : kind === 'video'
          ? NoteKind.KindVideo
          : NoteKind.KindUnknown,
    live_filter: kind === 'live' ? LibraryLiveFilter.LiveOnly : LibraryLiveFilter.LiveAny,
    sort,
  };
  const scope = JSON.stringify([settledSearch, kind, sort, input.author_id, hideDownloaded]);
  const [pageSelection, setPageSelection] = useState(() => ({
    scope,
    page: libraryState.pages.get(scope) || 1,
  }));
  const requestedPage =
    pageSelection.scope === scope ? pageSelection.page : libraryState.pages.get(scope) || 1;
  function showPage(number: number) {
    setPageSelection({ scope, page: number });
    rememberLibraryPage(scope, number);
  }
  const notes = useInfiniteQuery({
    queryKey: ['notes', scope],
    staleTime: 30000,
    gcTime: 300000,
    initialPageParam: input,
    queryFn: ({ pageParam, signal }) => listNotes(pageParam, signal),
    getNextPageParam: (page) =>
      page.has_more
        ? { ...input, before_at_ms: page.next_at_ms, before_id: page.next_id }
        : undefined,
  });
  useEffect(() => {
    const inactive = client
      .getQueryCache()
      .findAll({ queryKey: ['notes'] })
      .filter((q) => q.getObserversCount() === 0)
      .sort((a, b) => b.state.dataUpdatedAt - a.state.dataUpdatedAt);
    for (const query of inactive.slice(7))
      client.removeQueries({ queryKey: query.queryKey, exact: true });
  }, [client, scope]);
  const page = Math.min(requestedPage, notes.data?.pages.length || 1);
  const rows =
    notes.data?.pages[Math.min(page - 1, (notes.data?.pages.length || 1) - 1)]?.items ?? emptyNotes;
  const selected = [...selection.values()].map(
    (note) => rows.find((current) => current.id === note.id) || note,
  );
  const filtered = rows;
  const facets = notes.data?.pages[0]?.facets;
  useEffect(() => {
    if (rows.length) void ensureNoteCovers(rows.map((note) => note.id)).catch(() => undefined);
  }, [rows]);
  const manage = useMutation({
    mutationFn: async ({
      action,
      ids,
    }: {
      action: 'delete' | 'clear' | 'reparse';
      ids: string[];
    }) => {
      if (action === 'delete') await removeNotes(ids);
      else if (action === 'clear') await clearNoteCovers(ids);
      else {
        await reparseNotes(ids);
      }
    },
    onSuccess: (_, input) => {
      if (input.action === 'reparse') return;
      void client.invalidateQueries({ queryKey: ['notes'] });
      void client.invalidateQueries({ queryKey: ['workspace'] });
      void client.invalidateQueries({ queryKey: ['note-cover-stats'] });
      setCoverVersion((v) => v + 1);
      if (input.action === 'delete') {
        showPage(1);
        setSelection((old) => new Map([...old].filter(([id]) => !input.ids.includes(id))));
      }
      void message.success(input.action === 'delete' ? '已从笔记库删除' : '封面缓存已清除');
    },
    onError: (error: Error, input) => {
      if (input.action !== 'reparse') void message.error(error.message);
    },
  });
  function remove(ids: string[]) {
    confirmWithWindowGuard(modal, {
      title: '从笔记库删除 ' + ids.length + ' 条笔记？',
      content: '清除对应封面缓存，保留下载任务和已下载文件。',
      okText: '删除',
      cancelText: '取消',
      okButtonProps: { danger: true },
      onOk: () => manage.mutateAsync({ action: 'delete', ids }),
    });
  }
  const prepareBatch = useMutation({
    mutationFn: () => resolveNoteSummaries(selected.map((n) => n.id)),
    onSuccess: (result) => {
      setBatchTargets((result.items || []).map((n) => n.snapshot_id));
      setBatchOpen(!!result.items?.length);
    },
    retry: false,
  });
  async function nextPage() {
    if (page < (notes.data?.pages.length || 0)) {
      showPage(page + 1);
      return;
    }
    const result = await notes.fetchNextPage();
    if (!result.isError && (result.data?.pages.length || 0) > page) showPage(page + 1);
  }
  const allSelected = filtered.length > 0 && filtered.every((note) => selection.has(note.id));
  const someSelected = filtered.some((note) => selection.has(note.id));
  const toggleNote = (note: NoteSummary, checked: boolean) =>
    setSelection((current) => {
      const next = new Map(current);
      if (checked && next.size < 200) next.set(note.id, note);
      if (!checked) next.delete(note.id);
      return next;
    });
  const toggleVisible = (checked: boolean) =>
    setSelection((current) => {
      const next = new Map(current);
      for (const note of filtered) {
        if (checked && next.size < 200) next.set(note.id, note);
        if (!checked) next.delete(note.id);
      }
      return next;
    });
  const cancelSelection = () => {
    setSelection(new Map());
    setSelecting(false);
  };
  const clearFilters = () =>
    update({ q: undefined, kind: undefined, author: undefined, undownloaded: undefined });
  const hasFilters = !!search || kind !== 'all' || !!input.author_id || hideDownloaded;
  return (
    <div className="page workspace-page calm-page library-page">
      <div className="content-toolbar library-content-toolbar">
        <div className="content-toolbar-primary">
          <span className="library-result-count">{notes.data?.pages[0]?.total ?? '—'} 条笔记</span>
        </div>
        <div className="content-toolbar-actions">
          <Button
            type={selecting ? 'primary' : 'text'}
            aria-label={selecting ? '取消批量选择' : '批量选择'}
            icon={selecting ? <CloseOutlined /> : <CheckSquareOutlined />}
            onClick={() => (selecting ? cancelSelection() : setSelecting(true))}
          >
            {selecting ? '取消选择' : '选择'}
          </Button>
          <Dropdown
            trigger={['click']}
            menu={{
              items: [{ key: 'refresh', label: '刷新笔记', icon: <ReloadOutlined /> }],
              onClick: () => {
                showPage(1);
                void notes.refetch();
              },
            }}
          >
            <Button
              type="text"
              icon={<MoreOutlined />}
              aria-label="笔记库更多操作"
              loading={notes.isFetching && !notes.isPending && !notes.isFetchingNextPage}
            />
          </Dropdown>
        </div>
      </div>
      <div className="calm-toolbar">
        <FilterTabs
          value={kind}
          onChange={(value) => update({ kind: value === 'all' ? undefined : value })}
          label="笔记类型"
          items={[
            { value: 'all', label: '全部', count: facets?.all },
            { value: 'image', label: '图文', count: facets?.images },
            { value: 'video', label: '视频', count: facets?.videos },
            { value: 'live', label: 'LivePhoto', count: facets?.live },
          ]}
        />
        <div className="calm-toolbar-tools">
          <Tooltip title="隐藏已有成功下载任务的笔记；失败或部分完成的笔记仍保留">
            <Checkbox
              className="library-hide-downloaded"
              checked={hideDownloaded}
              onChange={(event) => update({ undownloaded: event.target.checked ? '1' : undefined })}
            >
              隐藏已下载
            </Checkbox>
          </Tooltip>
          <Input
            className="calm-search"
            prefix={<SearchOutlined />}
            placeholder="搜索笔记或作者"
            aria-label="搜索笔记"
            allowClear
            value={search}
            onChange={(event) => update({ q: event.target.value || undefined })}
          />
          <Select
            aria-label="笔记排序"
            value={sort}
            onChange={(value) =>
              update({ sort: value === LibrarySort.SortPublished ? 'published' : undefined })
            }
            options={[
              { value: LibrarySort.SortFetched, label: '最近解析' },
              { value: LibrarySort.SortPublished, label: '最近发布' },
            ]}
          />
          <Tooltip title={view === 'grid' ? '切换为列表' : '切换为卡片'}>
            <Button
              icon={view === 'grid' ? <TableOutlined /> : <AppstoreOutlined />}
              aria-label={view === 'grid' ? '列表视图' : '卡片视图'}
              onClick={() => update({ view: view === 'grid' ? 'list' : undefined })}
            />
          </Tooltip>
        </div>
      </div>
      {selecting && (
        <div className="selection-toolbar" role="region" aria-label="批量下载操作">
          <Checkbox
            aria-label="选择当前结果"
            checked={allSelected}
            indeterminate={someSelected && !allSelected}
            disabled={!filtered.length || (selection.size >= 200 && !someSelected)}
            onChange={(event) => toggleVisible(event.target.checked)}
          >
            全选
          </Checkbox>
          <span>
            {selected.length ? '已选 ' + selected.length + ' 条' : '选择想下载的笔记'}
            {selected.length >= 200 && <small>（最多 200 条）</small>}
          </span>
          <Button
            type="primary"
            size="small"
            icon={<DownloadOutlined />}
            disabled={!selected.length}
            loading={prepareBatch.isPending}
            onClick={() => prepareBatch.mutate()}
          >
            批量下载
          </Button>
          <Button
            size="small"
            icon={<ReloadOutlined />}
            disabled={!selected.length || manage.isPending}
            onClick={() => manage.mutate({ action: 'reparse', ids: selected.map((n) => n.id) })}
          >
            重新解析
          </Button>
          <Button
            size="small"
            icon={<ClearOutlined />}
            disabled={!selected.length || manage.isPending}
            onClick={() => manage.mutate({ action: 'clear', ids: selected.map((n) => n.id) })}
          >
            清封面
          </Button>
          <Button
            size="small"
            danger
            icon={<DeleteOutlined />}
            disabled={!selected.length || manage.isPending}
            onClick={() => remove(selected.map((n) => n.id))}
          >
            删除
          </Button>
        </div>
      )}
      <div className="library-scroll" role="region" aria-label="笔记库内容">
        {notes.isError && (
          <Alert
            className="workspace-alert"
            type="error"
            showIcon
            title="加载失败"
            description={notes.error.message}
            action={<Button onClick={() => void notes.refetch()}>重试</Button>}
          />
        )}
        {prepareBatch.isError && (
          <Alert
            className="workspace-alert"
            type="error"
            title="下载准备失败"
            description={prepareBatch.error.message}
            action={<Button onClick={() => prepareBatch.mutate()}>重试</Button>}
          />
        )}
        {!!prepareBatch.data?.missing_ids?.length && (
          <Alert
            className="workspace-alert"
            type="warning"
            title={prepareBatch.data.missing_ids.length + ' 条笔记不可用'}
            description="已保留可用笔记，可重新选择后继续。"
          />
        )}
        {notes.isPending ? (
          <WorkspaceSkeleton />
        ) : !filtered.length ? (
          !notes.isError && (
            <WorkspaceEmpty
              icon={<FileImageOutlined />}
              title={hasFilters ? '没有找到匹配的笔记' : '还没有保存的笔记'}
              description={
                hasFilters ? '换个关键词或分类试试。' : '解析作品链接，内容就会出现在这里。'
              }
              action={hasFilters ? '清除筛选' : '解析笔记'}
              onAction={() => (hasFilters ? clearFilters() : void navigate('/parse'))}
            />
          )
        ) : (
          <div className={view === 'grid' ? 'collection-grid' : 'collection-list'}>
            {filtered.map((note) => {
              const checked = selection.has(note.id);
              const disabled = selecting && selection.size >= 200 && !checked;
              const openNote = () => (selecting ? toggleNote(note, !checked) : setDetail(note));
              return (
                <article
                  className={'collection-note' + (checked ? ' is-selected' : '')}
                  key={note.id}
                >
                  <div className="collection-cover">
                    <button
                      type="button"
                      className="note-cover-link"
                      aria-label={
                        (selecting ? '切换选择：' : '查看笔记：') + (note.title || note.id)
                      }
                      disabled={disabled}
                      title={selecting ? undefined : '解析于 ' + formatTime(note.fetched_at_ms)}
                      onClick={openNote}
                    >
                      <NoteCover
                        key={note.id + ':' + coverVersion}
                        src={note.cover_url}
                        title={note.title}
                        noteID={note.id}
                        version={note.snapshot_id + ':' + coverVersion}
                      />
                    </button>
                    {selecting && (
                      <Checkbox
                        className="note-card-checkbox"
                        aria-label={'选择笔记：' + (note.title || note.id)}
                        checked={checked}
                        disabled={disabled}
                        onChange={(event) => toggleNote(note, event.target.checked)}
                      />
                    )}
                    {note.kind === NoteKind.KindVideo && (
                      <span className="collection-play" aria-label="视频笔记">
                        <PlayCircleOutlined />
                      </span>
                    )}
                    {(note.has_live_photo || note.image_count > 1) && (
                      <span className="collection-cover-label">
                        {note.has_live_photo ? 'LivePhoto' : note.image_count + ' 张'}
                      </span>
                    )}
                  </div>
                  <div className="collection-caption">
                    <button
                      type="button"
                      className="workspace-title-button collection-title"
                      onClick={openNote}
                      disabled={disabled}
                    >
                      {note.title || '无标题笔记'}
                    </button>
                    <div className="collection-author">
                      <span className="note-platform-tag" title="来源平台">
                        {platformShortLabels[note.platform]}
                      </span>
                      <AuthorLink
                        platform={note.platform}
                        userID={note.author_id}
                        name={note.author_name}
                        avatarURL={note.author_avatar}
                        accountID={note.account_id}
                      />
                      <Tooltip title="下载笔记">
                        <Button
                          type="text"
                          size="small"
                          icon={<DownloadOutlined />}
                          aria-label={'下载笔记：' + (note.title || note.id)}
                          onClick={() => setDownloadNote(note)}
                        />
                      </Tooltip>
                      <Dropdown
                        trigger={['click']}
                        placement="bottomRight"
                        menu={{
                          items: [
                            { key: 'reparse', label: '重新解析', icon: <ReloadOutlined /> },
                            { key: 'clear', label: '清除封面缓存', icon: <ClearOutlined /> },
                            {
                              key: 'delete',
                              label: '从笔记库删除',
                              icon: <DeleteOutlined />,
                              danger: true,
                            },
                          ],
                          onClick: ({ key }) =>
                            key === 'delete'
                              ? remove([note.id])
                              : manage.mutate({
                                  action: key as 'clear' | 'reparse',
                                  ids: [note.id],
                                }),
                        }}
                      >
                        <Button
                          type="text"
                          size="small"
                          icon={<MoreOutlined />}
                          aria-label={'管理笔记：' + (note.title || note.id)}
                          disabled={manage.isPending}
                        />
                      </Dropdown>
                    </div>
                  </div>
                  {view === 'list' && (
                    <div className="collection-list-meta">
                      <span>{noteKindLabel(note.kind)}</span>
                      <time title={formatTime(note.fetched_at_ms)}>
                        {new Date(note.fetched_at_ms).toLocaleDateString('zh-CN')}
                      </time>
                    </div>
                  )}
                </article>
              );
            })}
          </div>
        )}
      </div>
      {!!notes.data && (
        <nav className="search-pagination" aria-label="笔记库分页">
          <span className="workspace-muted">
            本页 {rows.length} 条 · 匹配 {notes.data.pages[0].total ?? rows.length} 条
          </span>
          <div className="search-pagination-controls">
            <Button
              icon={<LeftOutlined />}
              aria-label="上一页本地笔记"
              disabled={page <= 1 || notes.isFetching}
              onClick={() => showPage(page - 1)}
            >
              上一页
            </Button>
            <span className="search-page-number">第 {page} 页</span>
            <Button
              icon={<RightOutlined />}
              aria-label="下一页本地笔记"
              loading={notes.isFetchingNextPage}
              disabled={notes.isFetching || !(page < notes.data.pages.length || notes.hasNextPage)}
              onClick={() => void nextPage()}
            >
              下一页
            </Button>
          </div>
        </nav>
      )}
      <CreateDownloadDrawer
        open={batchOpen}
        onClose={() => setBatchOpen(false)}
        snapshotID=""
        batchSnapshotIDs={batchTargets}
        title={'已选 ' + selected.length + ' 条笔记'}
      />
      {detail && (
        <AppModal
          open
          title={detail.title || '笔记详情'}
          width={1040}
          footer={null}
          onCancel={() => setDetail(null)}
          destroyOnHidden
        >
          <NoteContent snapshotID={detail.snapshot_id} />
        </AppModal>
      )}
      {downloadNote && (
        <CreateDownloadDrawer
          open
          onClose={() => setDownloadNote(null)}
          snapshotID={downloadNote.snapshot_id}
          title={downloadNote.title}
        />
      )}
    </div>
  );
}

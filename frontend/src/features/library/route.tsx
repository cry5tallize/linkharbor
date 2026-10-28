import { useEffect, useMemo, useRef, useState } from 'react';
import { Alert, App, Button, Input, Segmented, Select, Skeleton, Tag, Typography } from 'antd';
import { SafeTooltip as Tooltip } from '@/shared/components/SafeTooltip';
import {
  AppstoreOutlined,
  ExportOutlined,
  LeftOutlined,
  PictureOutlined,
  ReloadOutlined,
  SearchOutlined,
  TeamOutlined,
} from '@ant-design/icons';
import { useInfiniteQuery, useQuery, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from 'react-router';
import {
  LibraryAuthorSort,
  LibraryMediaFilter,
  LibrarySortOrder,
  Platform,
  type LibraryCursor,
  type LibraryItem,
} from '@/shared/contracts';
import { FilterTabs, WorkspaceEmpty } from '@/shared/components/Workspace';
import { UserAvatar } from '@/shared/components/UserAvatar';
import { usePageFilters } from '@/shared/hooks/use-page-filters';
import { useDebounced } from '@/shared/hooks/use-debounced';
import { isUserID } from '@/shared/navigation/user-space-target';
import {
  getLibraryAuthor,
  listLibraryAuthors,
  listLibraryItems,
  openAuthorProfile,
  openDownloadDirectory,
  openDownloadFile,
} from './api';
import { AuthorCard } from './AuthorCard';
import { MediaCard } from './MediaCard';
import { LibraryViewer } from './Viewer';
import { Waterfall } from './Waterfall';
import { formatBytesValue, formatCount, formatDay, mediaRatio, platformLabel } from './labels';

const FILE_PAGE_SIZE = 48;
const AUTHOR_PAGE_SIZE = 36;
const EMPTY_CURSOR: LibraryCursor = { rank: 0, sequence: 0, id: '' };

export function Component() {
  const { params, update } = usePageFilters();
  const { message } = App.useApp();
  const navigate = useNavigate();
  const client = useQueryClient();
  const view = params.get('view') === 'authors' ? 'authors' : 'files';
  const authorID = (params.get('author') || '').trim();
  const fromAuthors = params.get('from') === 'authors';
  const search = params.get('q') || '';
  const settledSearch = useDebounced(search.trim(), 220);
  const mediaParam = params.get('media') || 'all';
  const media = mediaFromParam(mediaParam);
  const sortParam = params.get('sort') || 'recent';
  const sort = sortFromParam(sortParam);
  const authorSortParam = params.get('asort') || 'recent';
  const authorSort = authorSortFromParam(authorSortParam);
  const platformParam = params.get('platform') || 'all';
  const platform = platformFromParam(platformParam);
  const mediaTab = mediaParamValue(media);
  const sortValue = sortParamValue(sort);
  const authorSortValue = authorSortParamValue(authorSort);
  const platformValue = platformParamValue(platform);
  const [viewer, setViewer] = useState<{ id: string; scope: string } | null>(null);
  const root = useRef<HTMLDivElement>(null);
  const fileLoadMore = useRef<HTMLDivElement>(null);
  const authorLoadMore = useRef<HTMLDivElement>(null);

  const fileScope = JSON.stringify([authorID, media, platform, settledSearch, sort]);
  const files = useInfiniteQuery({
    queryKey: ['library', 'items', fileScope],
    enabled: view === 'files' || !!authorID,
    initialPageParam: EMPTY_CURSOR,
    queryFn: ({ pageParam, signal }) =>
      listLibraryItems(
        {
          limit: FILE_PAGE_SIZE,
          media,
          platform,
          author_id: authorID,
          search: settledSearch,
          sort,
          after: pageParam,
        },
        signal,
      ),
    getNextPageParam: (last) => (last.has_more ? last.next : undefined),
    staleTime: 30_000,
    gcTime: 300_000,
    retry: false,
  });

  const authorScope = JSON.stringify([platform, settledSearch, authorSort]);
  const authors = useInfiniteQuery({
    queryKey: ['library', 'authors', authorScope],
    enabled: view === 'authors' && !authorID,
    initialPageParam: EMPTY_CURSOR,
    queryFn: ({ pageParam, signal }) =>
      listLibraryAuthors(
        {
          limit: AUTHOR_PAGE_SIZE,
          platform,
          search: settledSearch,
          sort: authorSort,
          after: pageParam,
        },
        signal,
      ),
    getNextPageParam: (last) => (last.has_more ? last.next : undefined),
    staleTime: 30_000,
    gcTime: 300_000,
    retry: false,
  });

  const author = useQuery({
    queryKey: ['library', 'author', authorID],
    enabled: !!authorID,
    queryFn: ({ signal }) => getLibraryAuthor(authorID, signal),
    staleTime: 60_000,
    retry: false,
  });

  const items = useMemo(
    () => (files.data?.pages ?? []).flatMap((page) => page.items ?? []),
    [files.data],
  );
  const authorItems = useMemo(
    () => (authors.data?.pages ?? []).flatMap((page) => page.items ?? []),
    [authors.data],
  );
  const firstPage = files.data?.pages[0];
  const facets = firstPage?.facets;
  const total = firstPage?.total ?? 0;
  const authorTotal = authors.data?.pages[0]?.total ?? 0;

  const {
    hasNextPage: hasMoreFiles,
    isFetchingNextPage: loadingFiles,
    fetchNextPage: moreFiles,
  } = files;
  const {
    hasNextPage: hasMoreAuthors,
    isFetchingNextPage: loadingAuthors,
    fetchNextPage: moreAuthors,
  } = authors;

  useEffect(() => {
    const element = fileLoadMore.current;
    if (!element || !hasMoreFiles || loadingFiles || typeof IntersectionObserver !== 'function')
      return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) void moreFiles();
      },
      { rootMargin: '720px' },
    );
    observer.observe(element);
    return () => observer.disconnect();
  }, [hasMoreFiles, loadingFiles, moreFiles]);

  useEffect(() => {
    const element = authorLoadMore.current;
    if (!element || !hasMoreAuthors || loadingAuthors || typeof IntersectionObserver !== 'function')
      return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) void moreAuthors();
      },
      { rootMargin: '720px' },
    );
    observer.observe(element);
    return () => observer.disconnect();
  }, [hasMoreAuthors, loadingAuthors, moreAuthors]);

  useEffect(() => {
    const container = root.current?.closest('.page-content');
    if (container) container.scrollTop = 0;
  }, [authorID, view]);

  const viewing = viewer?.scope === fileScope;
  const viewerIndex = viewing ? items.findIndex((item) => item.id === viewer.id) : -1;

  const estimate = useMemo(
    () => (item: LibraryItem, columnWidth: number) => columnWidth / mediaRatio(item) + 72,
    [],
  );

  const run = async (action: () => Promise<void>, failure: string) => {
    try {
      await action();
    } catch (error) {
      void message.error((error as Error).message || failure);
    }
  };

  function openAuthor(id: string) {
    if (!id) return;
    setViewer(null);
    update({
      author: id,
      view: undefined,
      from: view === 'authors' ? 'authors' : undefined,
      q: undefined,
      media: undefined,
      sort: undefined,
      platform: undefined,
    });
  }

  function closeAuthor() {
    setViewer(null);
    update({ author: undefined, from: undefined, view: fromAuthors ? 'authors' : undefined });
  }

  function switchView(next: 'files' | 'authors') {
    setViewer(null);
    update({
      view: next === 'authors' ? 'authors' : undefined,
      author: undefined,
      from: undefined,
      q: undefined,
      media: undefined,
      sort: undefined,
    });
  }

  function clearFilters() {
    update({
      q: undefined,
      media: undefined,
      platform: undefined,
      sort: undefined,
      ...(authorID ? {} : { author: undefined, from: undefined }),
    });
  }

  const refresh = () => void client.invalidateQueries({ queryKey: ['library'] });
  const hasFilters =
    !!search || media !== LibraryMediaFilter.FilterAll || platform !== Platform.Unknown;
  const showAuthorView = view === 'authors' && !authorID;
  const busy = showAuthorView ? authors.isFetching : files.isFetching;
  const backgroundBusy = showAuthorView
    ? authors.isFetching && !authors.isPending
    : files.isFetching && !files.isPending;
  const mediaTabs = [
    { value: 'all', label: '全部', count: facets?.files },
    { value: 'image', label: '图片', count: facets?.images },
    { value: 'video', label: '视频', count: facets?.videos },
    { value: 'motion', label: '实况', count: facets?.motions },
    { value: 'doc', label: '文档', count: facets?.documents },
  ];

  return (
    <div ref={root} className="page workspace-page calm-page library-space-page">
      <div className="content-toolbar library-content-toolbar">
        <div className="content-toolbar-primary">
          {showAuthorView ? (
            <>
              <span className="library-result-count">
                {authors.isPending ? '—' : formatCount(authorTotal)} 位本地作者
              </span>
              <span className="library-result-meta">按作者整理这台电脑上已保存的作品</span>
            </>
          ) : (
            <>
              <span className="library-result-count">
                {files.isPending ? '—' : formatCount(total)} 个文件
              </span>
              {firstPage && !authorID && (
                <span className="library-result-meta">
                  · {formatBytesValue(firstPage.bytes)} · {formatCount(firstPage.authors)} 位作者
                </span>
              )}
            </>
          )}
        </div>
        <div className="content-toolbar-actions">
          <Segmented
            className="library-view-switch"
            aria-label="本地空间视图"
            value={view}
            options={[
              {
                value: 'files',
                label: (
                  <>
                    <AppstoreOutlined aria-hidden="true" />
                    <span>瀑布流</span>
                  </>
                ),
              },
              {
                value: 'authors',
                label: (
                  <>
                    <TeamOutlined aria-hidden="true" />
                    <span>本地作者</span>
                  </>
                ),
              },
            ]}
            onChange={(value) => switchView(value as 'files' | 'authors')}
          />
          <Tooltip title="刷新本地空间">
            <Button
              type="text"
              icon={<ReloadOutlined />}
              aria-label="刷新本地空间"
              loading={backgroundBusy}
              onClick={refresh}
            />
          </Tooltip>
        </div>
      </div>

      {authorID && (
        <AuthorBand
          id={authorID}
          name={author.data?.name}
          avatarURL={author.data?.avatar_url}
          platform={author.data?.platform}
          files={author.data?.files}
          notes={author.data?.notes}
          bytes={author.data?.bytes}
          lastAtMS={author.data?.last_at_ms}
          pending={author.isPending}
          error={author.isError ? author.error.message : ''}
          backLabel={fromAuthors ? '返回本地作者' : '返回本地空间'}
          onBack={closeAuthor}
          onRetry={() => void author.refetch()}
          onOpenProfile={() =>
            void run(() => openAuthorProfile(authorID), '无法在浏览器打开用户主页')
          }
        />
      )}

      <div className="calm-toolbar library-toolbar">
        {showAuthorView ? (
          <span className="library-scope-label">
            <TeamOutlined aria-hidden="true" /> 按作者分组
          </span>
        ) : (
          <FilterTabs
            label="文件类型"
            value={mediaTab}
            onChange={(value) => update({ media: value === 'all' ? undefined : value })}
            items={mediaTabs}
          />
        )}
        <div className="calm-toolbar-tools">
          <Input
            className="calm-search"
            prefix={<SearchOutlined />}
            aria-label={showAuthorView ? '搜索本地作者' : '搜索本地文件'}
            placeholder={showAuthorView ? '搜索本地作者' : '搜索标题、作者或文件名'}
            allowClear
            value={search}
            onChange={(event) => update({ q: event.target.value || undefined })}
          />
          <Select
            aria-label="来源平台"
            value={platformValue}
            onChange={(value) => update({ platform: value === 'all' ? undefined : value })}
            options={[
              { value: 'all', label: '全部平台' },
              { value: 'xhs', label: '小红书' },
              { value: 'ks', label: '快手' },
            ]}
          />
          {showAuthorView ? (
            <Select
              aria-label="作者排序"
              value={authorSortValue}
              onChange={(value) => update({ asort: value === 'recent' ? undefined : value })}
              options={[
                { value: 'recent', label: '最近下载' },
                { value: 'files', label: '文件最多' },
              ]}
            />
          ) : (
            <Select
              aria-label="文件排序"
              value={sortValue}
              onChange={(value) => update({ sort: value === 'recent' ? undefined : value })}
              options={[
                { value: 'recent', label: '最近下载' },
                { value: 'oldest', label: '最早下载' },
                { value: 'largest', label: '文件最大' },
              ]}
            />
          )}
        </div>
      </div>

      <div
        className="library-content"
        role="region"
        aria-label={showAuthorView ? '本地作者列表' : '本地文件列表'}
        aria-busy={busy}
      >
        {showAuthorView ? (
          <>
            {authors.isError && (
              <Alert
                className="workspace-alert"
                type="error"
                showIcon
                title="本地作者加载失败"
                description={authors.error.message}
                action={<Button onClick={() => void authors.refetch()}>重试</Button>}
              />
            )}
            {authors.isPending ? (
              <AuthorSkeleton />
            ) : authorItems.length ? (
              <div className="library-authors">
                {authorItems.map((entry) => (
                  <AuthorCard key={entry.id} author={entry} onOpen={() => openAuthor(entry.id)} />
                ))}
              </div>
            ) : (
              !authors.isError && (
                <WorkspaceEmpty
                  icon={<TeamOutlined />}
                  title={settledSearch ? '没有找到匹配的本地作者' : '还没有本地作者'}
                  description={
                    settledSearch
                      ? '换个关键词或清空筛选试试。'
                      : '完成一次下载后，作者会自动聚合到这里。'
                  }
                  action={
                    settledSearch || platform !== Platform.Unknown ? '清除筛选' : '去选择下载'
                  }
                  onAction={() =>
                    settledSearch || platform !== Platform.Unknown
                      ? clearFilters()
                      : void navigate('/notes')
                  }
                />
              )
            )}
            <div className="library-load-more" ref={authorLoadMore}>
              {hasMoreAuthors ? (
                <Button loading={loadingAuthors} onClick={() => void moreAuthors()}>
                  加载更多作者
                </Button>
              ) : (
                authorItems.length > 0 && (
                  <span className="workspace-muted">
                    已显示全部 {formatCount(authorTotal)} 位本地作者
                  </span>
                )
              )}
            </div>
          </>
        ) : (
          <>
            {files.isError && (
              <Alert
                className="workspace-alert"
                type="error"
                showIcon
                title="本地文件加载失败"
                description={files.error.message}
                action={<Button onClick={() => void files.refetch()}>重试</Button>}
              />
            )}
            {files.isPending ? (
              <WaterfallSkeleton />
            ) : items.length ? (
              <Waterfall
                items={items}
                getKey={(item) => item.id}
                estimate={estimate}
                label="本地文件瀑布流"
                renderItem={(item) => (
                  <MediaCard
                    key={item.id}
                    item={item}
                    onOpen={() => setViewer({ id: item.id, scope: fileScope })}
                    actions={{
                      openFile: () =>
                        void run(() => openDownloadFile(item.task_id, item.id), '无法打开文件'),
                      openFolder: () =>
                        void run(() => openDownloadDirectory(item.task_id), '无法打开所在文件夹'),
                      openNote: () =>
                        void navigate(
                          '/notes/' +
                            item.note_id +
                            '?snapshot=' +
                            encodeURIComponent(item.snapshot_id),
                        ),
                      openTask: () =>
                        void navigate(
                          '/downloads?task=' +
                            encodeURIComponent(item.task_id) +
                            '&file=' +
                            encodeURIComponent(item.id),
                        ),
                      openAuthor: () => openAuthor(item.author_id),
                    }}
                  />
                )}
              />
            ) : (
              !files.isError && (
                <WorkspaceEmpty
                  icon={<PictureOutlined />}
                  title={hasFilters ? '没有找到匹配的文件' : '本地空间还是空的'}
                  description={
                    hasFilters
                      ? '换个关键词、类型或平台试试。'
                      : '图片、视频和实况下载完成后会出现在这里，可按瀑布流浏览或按作者整理。'
                  }
                  action={hasFilters ? '清除筛选' : '去选择下载'}
                  onAction={() => (hasFilters ? clearFilters() : void navigate('/notes'))}
                />
              )
            )}
            <div className="library-load-more" ref={fileLoadMore}>
              {hasMoreFiles ? (
                <Button loading={loadingFiles} onClick={() => void moreFiles()}>
                  加载更多文件
                </Button>
              ) : (
                items.length > 0 && (
                  <span className="workspace-muted">
                    已加载全部 {formatCount(items.length)} 个文件
                  </span>
                )
              )}
            </div>
          </>
        )}
      </div>

      {viewerIndex >= 0 && (
        <LibraryViewer
          items={items}
          index={viewerIndex}
          onIndex={(next) => setViewer(viewer ? { ...viewer, id: items[next]?.id || '' } : null)}
          onClose={() => setViewer(null)}
          hasMore={hasMoreFiles}
          loadingMore={loadingFiles}
          onLoadMore={() => void moreFiles()}
          onOpenAuthor={(item) => openAuthor(item.author_id)}
        />
      )}
    </div>
  );
}

function AuthorBand({
  id,
  name,
  avatarURL,
  platform,
  files,
  notes,
  bytes,
  lastAtMS,
  pending,
  error,
  backLabel,
  onBack,
  onRetry,
  onOpenProfile,
}: {
  id: string;
  name?: string;
  avatarURL?: string;
  platform?: Platform;
  files?: number;
  notes?: number;
  bytes?: number;
  lastAtMS?: number;
  pending: boolean;
  error: string;
  backLabel: string;
  onBack: () => void;
  onRetry: () => void;
  onOpenProfile: () => void;
}) {
  return (
    <section className="library-author-band" aria-label="本地作者信息">
      <Tooltip title={backLabel}>
        <Button
          type="text"
          className="library-author-back"
          icon={<LeftOutlined />}
          aria-label={backLabel}
          onClick={onBack}
        />
      </Tooltip>
      {pending ? (
        <div className="library-author-band-loading">
          <Skeleton avatar active paragraph={{ rows: 1 }} />
        </div>
      ) : error ? (
        <Alert
          type="warning"
          showIcon
          title="本地作者信息不可用"
          description={error}
          action={<Button onClick={onRetry}>重试</Button>}
        />
      ) : (
        <>
          <UserAvatar url={avatarURL} name={name || '作者'} size={54} />
          <div className="library-author-band-copy">
            <div className="library-author-band-title">
              <h2 title={name}>{name || '未知作者'}</h2>
              <Tag variant="filled">{platformLabel(platform ?? Platform.Unknown)}</Tag>
            </div>
            <Typography.Text
              className="library-author-band-id"
              type="secondary"
              copyable={{ text: id }}
            >
              {id}
            </Typography.Text>
          </div>
          <dl className="library-author-band-stats">
            <div>
              <dt>文件</dt>
              <dd>{formatCount(files)}</dd>
            </div>
            <div>
              <dt>笔记</dt>
              <dd>{formatCount(notes)}</dd>
            </div>
            <div>
              <dt>占用</dt>
              <dd>{formatBytesValue(bytes)}</dd>
            </div>
            <div>
              <dt>最近下载</dt>
              <dd>{formatDay(lastAtMS)}</dd>
            </div>
          </dl>
          {isUserID(id) && (
            <Tooltip title="在浏览器打开平台主页">
              <Button
                className="library-author-band-profile"
                icon={<ExportOutlined />}
                aria-label="在浏览器打开作者主页"
                onClick={onOpenProfile}
              />
            </Tooltip>
          )}
        </>
      )}
    </section>
  );
}

function WaterfallSkeleton() {
  const heights = [210, 286, 176, 244, 196, 264, 158, 226];
  return (
    <div className="library-waterfall library-skeleton-waterfall" aria-hidden="true">
      {[0, 1, 2, 3].map((column) => (
        <div className="library-waterfall-column" key={column}>
          {[0, 1].map((row) => (
            <div
              className="library-skeleton-card"
              key={row}
              style={{ height: heights[(column * 2 + row) % heights.length] }}
            />
          ))}
        </div>
      ))}
    </div>
  );
}

function AuthorSkeleton() {
  return (
    <div className="library-authors" aria-hidden="true">
      {Array.from({ length: 8 }, (_, index) => (
        <div className="library-author-card is-skeleton" key={index}>
          <span className="library-skeleton-cover" />
          <span className="library-skeleton-lines">
            <i />
            <i />
            <i />
          </span>
        </div>
      ))}
    </div>
  );
}

function mediaFromParam(value: string): LibraryMediaFilter {
  switch (value) {
    case 'image':
      return LibraryMediaFilter.FilterImages;
    case 'video':
      return LibraryMediaFilter.FilterVideos;
    case 'motion':
      return LibraryMediaFilter.FilterMotions;
    case 'doc':
      return LibraryMediaFilter.FilterDocuments;
    default:
      return LibraryMediaFilter.FilterAll;
  }
}

function mediaParamValue(media: LibraryMediaFilter) {
  switch (media) {
    case LibraryMediaFilter.FilterImages:
      return 'image';
    case LibraryMediaFilter.FilterVideos:
      return 'video';
    case LibraryMediaFilter.FilterMotions:
      return 'motion';
    case LibraryMediaFilter.FilterDocuments:
      return 'doc';
    default:
      return 'all';
  }
}

function sortFromParam(value: string): LibrarySortOrder {
  if (value === 'oldest') return LibrarySortOrder.SortOldest;
  if (value === 'largest') return LibrarySortOrder.SortLargest;
  return LibrarySortOrder.SortRecent;
}

function sortParamValue(sort: LibrarySortOrder) {
  if (sort === LibrarySortOrder.SortOldest) return 'oldest';
  if (sort === LibrarySortOrder.SortLargest) return 'largest';
  return 'recent';
}

function authorSortFromParam(value: string): LibraryAuthorSort {
  return value === 'files' ? LibraryAuthorSort.AuthorFiles : LibraryAuthorSort.AuthorRecent;
}

function authorSortParamValue(sort: LibraryAuthorSort) {
  return sort === LibraryAuthorSort.AuthorFiles ? 'files' : 'recent';
}

function platformFromParam(value: string): Platform {
  if (value === 'xhs') return Platform.XHS;
  if (value === 'ks') return Platform.Kuaishou;
  return Platform.Unknown;
}

function platformParamValue(platform: Platform) {
  if (platform === Platform.XHS) return 'xhs';
  if (platform === Platform.Kuaishou) return 'ks';
  return 'all';
}

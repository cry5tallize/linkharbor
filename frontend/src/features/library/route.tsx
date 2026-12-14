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
  PlayCircleOutlined,
  FilterOutlined,
  SwapOutlined,
} from '@ant-design/icons';
import {
  useInfiniteQuery,
  useQuery,
  useQueryClient,
  type InfiniteData,
} from '@tanstack/react-query';
import { useNavigate } from 'react-router';
import {
  LibraryAuthorSort,
  LibraryMediaFilter,
  LibrarySortOrder,
  Platform,
  type LibraryCursor,
  type LibraryPage,
  type LibraryWork,
} from '@/shared/contracts';
import { FilterTabs, WorkspaceEmpty } from '@/shared/components/Workspace';
import { UserAvatar } from '@/shared/components/UserAvatar';
import { useSearchInput } from '@/shared/hooks/use-search-input';
import { usePageFilters } from '@/shared/hooks/use-page-filters';
import { useDebounced } from '@/shared/hooks/use-debounced';
import { isUserID } from '@/shared/navigation/user-space-target';
import { getLibraryAuthor, listLibraryAuthors, listLibraryWorks, openAuthorProfile } from './api';
import { AuthorCard } from './AuthorCard';
import { WorkCard } from './WorkCard';
import { LibraryViewer } from './Viewer';
import { Waterfall } from './Waterfall';
import { ImmersiveFeed } from './ImmersiveFeed';
import { LocalNoteDrawer } from './LocalNoteDrawer';
import { feedSession, newFeedSession, cacheFeedPages } from './feed-session';
import { formatBytesValue, formatCount, formatDay, platformLabel, workCardRatio } from './labels';

const WORK_PAGE_SIZE = 30;
const AUTHOR_PAGE_SIZE = 36;
const EMPTY_CURSOR: LibraryCursor = { rank: 0, sequence: 0, id: '' };

export function Component() {
  const { params, update } = usePageFilters();
  const { message } = App.useApp();
  const navigate = useNavigate();
  const client = useQueryClient();
  const view =
    params.get('view') === 'authors' ? 'authors' : params.get('view') === 'feed' ? 'feed' : 'files';
  const authorID = (params.get('author') || '').trim();
  const fromAuthors = params.get('from') === 'authors';
  const search = params.get('q') || '';
  const searchInput = useSearchInput(search, (q) => update({ q: q || undefined }));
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
  const [viewer, setViewer] = useState<{ noteID: string; scope: string } | null>(null);
  const [noteWork, setNoteWork] = useState<LibraryWork | null>(null);
  const root = useRef<HTMLDivElement>(null);
  const workLoadMore = useRef<HTMLDivElement>(null);
  const authorLoadMore = useRef<HTMLDivElement>(null);

  const feedBase = JSON.stringify([authorID, media, platform, settledSearch]);
  const [feedState, setFeedState] = useState(() => ({
    scope: feedBase,
    session: feedSession(feedBase),
  }));
  const [showFeedFilters, setShowFeedFilters] = useState(false);
  const session = feedState.scope === feedBase ? feedState.session : feedSession(feedBase);
  const workScope = JSON.stringify([
    authorID,
    media,
    platform,
    settledSearch,
    view === 'feed' ? session.seed : sort,
    view === 'feed',
  ]);
  const works = useInfiniteQuery<
    LibraryPage,
    Error,
    InfiniteData<LibraryPage, LibraryCursor>,
    readonly string[],
    LibraryCursor
  >({
    queryKey: ['library', 'works', workScope],
    enabled: view !== 'authors' || !!authorID,
    initialPageParam: EMPTY_CURSOR,
    initialData: view === 'feed' ? session.data : undefined,
    queryFn: ({ pageParam, signal }) =>
      listLibraryWorks(
        {
          limit: WORK_PAGE_SIZE,
          media,
          platform,
          author_id: authorID,
          search: settledSearch,
          sort: view === 'feed' ? LibrarySortOrder.SortShuffle : sort,
          seed: view === 'feed' ? session.seed : undefined,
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

  const workItems = useMemo(
    () => (works.data?.pages ?? []).flatMap((page) => page.items ?? []),
    [works.data],
  );
  const authorItems = useMemo(
    () => (authors.data?.pages ?? []).flatMap((page) => page.items ?? []),
    [authors.data],
  );
  useEffect(() => {
    if (view === 'feed' && works.data) cacheFeedPages(session, works.data);
  }, [view, works.data, session]);
  const firstPage = works.data?.pages[0];
  const facets = firstPage?.facets;
  const total = firstPage?.total ?? 0;
  const authorTotal = authors.data?.pages[0]?.total ?? 0;

  const {
    hasNextPage: hasMoreWorks,
    isFetchingNextPage: loadingWorks,
    fetchNextPage: moreWorks,
  } = works;
  const {
    hasNextPage: hasMoreAuthors,
    isFetchingNextPage: loadingAuthors,
    fetchNextPage: moreAuthors,
  } = authors;

  useEffect(() => {
    const element = workLoadMore.current;
    if (!element || !hasMoreWorks || loadingWorks || typeof IntersectionObserver !== 'function')
      return;
    const observer = new IntersectionObserver(
      (entries) => {
        if (entries.some((entry) => entry.isIntersecting)) void moreWorks();
      },
      { rootMargin: '720px' },
    );
    observer.observe(element);
    return () => observer.disconnect();
  }, [hasMoreWorks, loadingWorks, moreWorks, view]);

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

  const viewing = viewer?.scope === workScope;
  const viewerIndex = viewing ? workItems.findIndex((work) => work.note_id === viewer.noteID) : -1;

  const estimate = useMemo(
    () => (work: LibraryWork, columnWidth: number) => columnWidth / workCardRatio(work) + 74,
    [],
  );

  const run = async (action: () => Promise<void>, failure: string) => {
    try {
      await action();
    } catch (error) {
      void message.error((error as Error).message || failure);
    }
  };

  function showWorkAt(index: number) {
    const target = workItems[index];
    if (!target) return;
    setViewer({ noteID: target.note_id, scope: workScope });
  }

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

  function switchView(next: 'files' | 'authors' | 'feed') {
    setViewer(null);
    if (next !== 'authors' && view !== 'authors') {
      update({ view: next === 'feed' ? 'feed' : undefined });
      return;
    }
    update({
      view: next === 'files' ? undefined : next,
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
  const busy = showAuthorView ? authors.isFetching : works.isFetching;
  const backgroundBusy = showAuthorView
    ? authors.isFetching && !authors.isPending
    : works.isFetching && !works.isPending;
  const mediaTabs = [
    { value: 'all', label: '全部', count: facets?.works },
    { value: 'image', label: '图片', count: facets?.images },
    { value: 'video', label: '视频', count: facets?.videos },
    { value: 'motion', label: '实况', count: facets?.motions },
  ];

  return (
    <div
      ref={root}
      className={
        'page workspace-page calm-page library-space-page' +
        (view === 'feed' ? ' is-feed' + (showFeedFilters ? ' feed-filters-open' : '') : '')
      }
    >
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
                {works.isPending ? '—' : formatCount(total)} 个作品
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
          {view === 'feed' && (
            <Button
              type="text"
              icon={<FilterOutlined />}
              aria-label="显示或收起筛选"
              aria-expanded={showFeedFilters}
              onClick={() => setShowFeedFilters(!showFeedFilters)}
            >
              筛选
            </Button>
          )}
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
                    <span>作品</span>
                  </>
                ),
              },
              {
                value: 'feed',
                label: (
                  <>
                    <PlayCircleOutlined aria-hidden="true" />
                    <span>沉浸浏览</span>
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
            onChange={(value) => switchView(value as 'files' | 'authors' | 'feed')}
          />
          <Tooltip title={view === 'feed' ? '换一批作品' : '刷新本地空间'}>
            <Button
              type="text"
              icon={view === 'feed' ? <SwapOutlined /> : <ReloadOutlined />}
              aria-label={view === 'feed' ? '换一批作品' : '刷新本地空间'}
              loading={backgroundBusy}
              onClick={() => {
                if (view === 'feed') {
                  setFeedState({ scope: feedBase, session: newFeedSession(feedBase) });
                } else refresh();
              }}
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
          works={author.data?.works}
          images={author.data?.images}
          videos={author.data?.videos}
          motions={author.data?.motions}
          bytes={author.data?.bytes}
          lastAtMS={author.data?.last_at_ms}
          pending={author.isPending}
          error={author.isError ? author.error.message : ''}
          backLabel={fromAuthors ? '返回本地作者' : '返回本地空间'}
          onBack={closeAuthor}
          onRetry={() => void author.refetch()}
          onOpenProfile={() =>
            void run(
              () => openAuthorProfile(authorID, author.data?.platform),
              '无法在浏览器打开用户主页',
            )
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
            label="作品类型"
            value={mediaTab}
            onChange={(value) => update({ media: value === 'all' ? undefined : value })}
            items={mediaTabs}
          />
        )}
        <div className="calm-toolbar-tools">
          <Input
            className="calm-search"
            prefix={<SearchOutlined />}
            aria-label={showAuthorView ? '搜索本地作者' : '搜索本地作品'}
            placeholder={showAuthorView ? '搜索本地作者' : '搜索标题或作者'}
            allowClear
            {...searchInput}
          />
          <Select
            aria-label="来源平台"
            value={platformValue}
            onChange={(value) => update({ platform: value === 'all' ? undefined : value })}
            options={[
              { value: 'all', label: '全部平台' },
              { value: 'xhs', label: '小红书' },
              { value: 'ks', label: '快手' },
              { value: 'dy', label: '抖音' },
            ]}
          />
          {view === 'feed' ? null : showAuthorView ? (
            <Select
              aria-label="作者排序"
              value={authorSortValue}
              onChange={(value) => update({ asort: value === 'recent' ? undefined : value })}
              options={[
                { value: 'recent', label: '最近下载' },
                { value: 'works', label: '作品最多' },
              ]}
            />
          ) : (
            <Select
              aria-label="作品排序"
              value={sortValue}
              onChange={(value) => update({ sort: value === 'recent' ? undefined : value })}
              options={[
                { value: 'recent', label: '最近下载' },
                { value: 'oldest', label: '最早下载' },
                { value: 'largest', label: '占用最大' },
              ]}
            />
          )}
        </div>
      </div>

      <div
        className="library-content"
        role="region"
        aria-label={showAuthorView ? '本地作者列表' : '本地作品列表'}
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
            {works.isError && !(view === 'feed' && workItems.length) && (
              <Alert
                className="workspace-alert"
                type="error"
                showIcon
                title="本地作品加载失败"
                description={works.error.message}
                action={<Button onClick={() => void works.refetch()}>重试</Button>}
              />
            )}
            {works.isPending ? (
              <WaterfallSkeleton />
            ) : workItems.length && view === 'feed' ? (
              <ImmersiveFeed
                key={workScope}
                session={session}
                works={workItems}
                total={total}
                hasMore={!!hasMoreWorks}
                loading={loadingWorks}
                error={works.isFetchNextPageError ? works.error?.message : undefined}
                onLoadMore={moreWorks}
                onOpenAuthor={openAuthor}
                onOpenNote={setNoteWork}
              />
            ) : workItems.length ? (
              <Waterfall
                items={workItems}
                getKey={(work) => work.note_id}
                estimate={estimate}
                label="本地作品瀑布流"
                renderItem={(work) => (
                  <WorkCard
                    key={work.note_id}
                    work={work}
                    onOpen={() => setViewer({ noteID: work.note_id, scope: workScope })}
                    actions={{
                      openAuthor: () => openAuthor(work.author_id),
                      openNote: () => setNoteWork(work),
                      openTask: () => {
                        const media = work.media?.[0];
                        if (!media) {
                          void navigate('/downloads');
                          return;
                        }
                        void navigate(
                          '/downloads?task=' +
                            encodeURIComponent(media.task_id) +
                            '&file=' +
                            encodeURIComponent(media.id),
                        );
                      },
                    }}
                  />
                )}
              />
            ) : (
              !works.isError && (
                <WorkspaceEmpty
                  icon={<PictureOutlined />}
                  title={hasFilters ? '没有找到匹配的作品' : '本地空间还是空的'}
                  description={
                    hasFilters
                      ? '换个关键词、类型或平台试试。'
                      : '图片、视频和实况下载完成后会按笔记聚合到这里，可切换作者视图整理。'
                  }
                  action={hasFilters ? '清除筛选' : '去选择下载'}
                  onAction={() => (hasFilters ? clearFilters() : void navigate('/notes'))}
                />
              )
            )}
            {view !== 'feed' && (
              <div className="library-load-more" ref={workLoadMore}>
                {hasMoreWorks ? (
                  <Button loading={loadingWorks} onClick={() => void moreWorks()}>
                    加载更多作品
                  </Button>
                ) : (
                  workItems.length > 0 && (
                    <span className="workspace-muted">
                      已加载全部 {formatCount(workItems.length)} 个作品
                    </span>
                  )
                )}
              </div>
            )}
          </>
        )}
      </div>

      {viewerIndex >= 0 && (
        <LibraryViewer
          work={workItems[viewerIndex]}
          workIndex={viewerIndex}
          workTotal={workItems.length}
          onClose={() => setViewer(null)}
          onPreviousWork={() => showWorkAt(viewerIndex - 1)}
          onNextWork={() => showWorkAt(viewerIndex + 1)}
          onOpenAuthor={() => openAuthor(workItems[viewerIndex].author_id)}
          onOpenNote={() => setNoteWork(workItems[viewerIndex])}
        />
      )}
      <LocalNoteDrawer work={noteWork} onClose={() => setNoteWork(null)} />
    </div>
  );
}

function AuthorBand({
  id,
  name,
  avatarURL,
  platform,
  works,
  images,
  videos,
  motions,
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
  works?: number;
  images?: number;
  videos?: number;
  motions?: number;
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
              <dt>作品</dt>
              <dd>{formatCount(works)}</dd>
            </div>
            <div>
              <dt>媒体</dt>
              <dd>{formatCount((images || 0) + (videos || 0) + (motions || 0))}</dd>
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
  return value === 'works' ? LibraryAuthorSort.AuthorWorks : LibraryAuthorSort.AuthorRecent;
}

function authorSortParamValue(sort: LibraryAuthorSort) {
  return sort === LibraryAuthorSort.AuthorWorks ? 'works' : 'recent';
}

function platformFromParam(value: string): Platform {
  if (value === 'xhs') return Platform.XHS;
  if (value === 'ks') return Platform.Kuaishou;
  if (value === 'dy') return Platform.Douyin;
  return Platform.Unknown;
}

function platformParamValue(platform: Platform) {
  if (platform === Platform.XHS) return 'xhs';
  if (platform === Platform.Kuaishou) return 'ks';
  if (platform === Platform.Douyin) return 'dy';
  return 'all';
}

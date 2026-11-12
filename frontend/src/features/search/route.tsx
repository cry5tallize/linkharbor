import { lazy, Suspense, useEffect, useRef, useState } from 'react';
import { Alert, Button, Checkbox, Drawer, Input, Segmented, Select, Skeleton } from 'antd';
import { SafeTooltip as Tooltip } from '@/shared/components/SafeTooltip';
import {
  SearchOutlined,
  DownloadOutlined,
  CloseOutlined,
  ReloadOutlined,
  StopOutlined,
  LeftOutlined,
  RightOutlined,
} from '@ant-design/icons';
import {
  keepPreviousData,
  useInfiniteQuery,
  useQuery,
  useQueryClient,
  type InfiniteData,
} from '@tanstack/react-query';
import { useNavigate } from 'react-router';
import { AccountStatus, Platform, type SearchInput, type SearchPage } from '@/shared/contracts';
import { WorkspaceEmpty } from '@/shared/components/Workspace';
import { NoteSummaryCard } from '@/shared/components/NoteSummaryCard';
import { localCacheMetrics } from '@/shared/cache-observability';
import { UserAvatar } from '@/shared/components/UserAvatar';
import { listAccounts } from '@/features/accounts/api';
import { startSearch, nextSearchPage, prepareSearchNotes } from './api';
import { searchWorkspace, type SearchDraft, type SearchWork } from './state';
import { SearchCacheDetails } from './SearchCacheDetails';
const loadWorkDrawer = () => import('./SearchWorkContents');
const preloadWorkDrawer = () => {
  void loadWorkDrawer().catch(() => undefined);
};
const SearchWorkContents = lazy(() =>
  loadWorkDrawer().then((module) => ({ default: module.SearchWorkContents })),
);

const allSortOptions = [
  { value: 'general', label: '综合' },
  { value: 'time_descending', label: '最新' },
  { value: 'popularity_descending', label: '最多点赞' },
  { value: 'comment_descending', label: '最多评论' },
  { value: 'collect_descending', label: '最多收藏' },
];
const timeOptions = [
  { value: 0, label: '不限时间' },
  { value: 1, label: '一天内' },
  { value: 2, label: '一周内' },
  { value: 3, label: '半年内' },
];
const rangeOptions = [
  { value: 0, label: '全部范围' },
  { value: 1, label: '已看过' },
  { value: 2, label: '未看过' },
  { value: 3, label: '已关注' },
];
export function Component() {
  const navigate = useNavigate();
  const client = useQueryClient();
  const [platform, setPlatform] = useState(searchWorkspace.platform);
  const sortOptions = platform === Platform.Douyin ? allSortOptions.slice(0, 3) : allSortOptions;
  const [draft, setDraft] = useState<SearchDraft>(searchWorkspace.draft);
  const [submitted, setSubmitted] = useState<SearchInput | null>(searchWorkspace.submitted);
  const [selected, setSelected] = useState(() => new Set(searchWorkspace.selected));
  const [work, setWork] = useState<SearchWork | null>(searchWorkspace.work);
  const [recent, setRecent] = useState(searchWorkspace.recent);
  const [previousRequest, setPreviousRequest] = useState(searchWorkspace.previousRequest);
  const [page, setPage] = useState(searchWorkspace.page);
  const [credentialVersion, setCredentialVersion] = useState(searchWorkspace.credentialVersion);
  const [localHit, setLocalHit] = useState(searchWorkspace.localHit);
  const [localHits, setLocalHits] = useState(searchWorkspace.localHits);
  const [now, setNow] = useState(Date.now);
  const resultsAnchor = useRef<HTMLDivElement>(null);
  const activeRequest = useRef(submitted?.request_id);
  useEffect(() => {
    searchWorkspace.page = page;
  }, [page]);
  useEffect(() => {
    searchWorkspace.localHit = localHit;
    searchWorkspace.localHits = localHits;
  }, [localHit, localHits]);
  useEffect(() => {
    searchWorkspace.credentialVersion = credentialVersion;
  }, [credentialVersion]);
  const accounts = useQuery({
    queryKey: ['accounts'],
    queryFn: ({ signal }) => listAccounts(signal),
  });
  const available = (accounts.data || []).filter(
    (account) =>
      account.platform === platform &&
      account.enabled &&
      account.has_cookie &&
      ![
        AccountStatus.Expired,
        AccountStatus.Restricted,
        AccountStatus.Disabled,
        AccountStatus.Error,
      ].includes(account.status),
  );
  const account =
    available.find((item) => item.id === draft.account_id) ||
    (!draft.account_id ? available.find((item) => item.is_default) || available[0] : undefined);
  useEffect(() => {
    searchWorkspace.draft = draft;
  }, [draft]);
  useEffect(() => {
    searchWorkspace.submitted = submitted;
  }, [submitted]);
  useEffect(() => {
    searchWorkspace.selected = selected;
  }, [selected]);
  useEffect(() => {
    searchWorkspace.recent = recent;
  }, [recent]);
  useEffect(() => {
    searchWorkspace.previousRequest = previousRequest;
  }, [previousRequest]);
  const results = useInfiniteQuery({
    queryKey: ['search-results', submitted?.request_id],
    enabled: !!submitted,
    initialPageParam: 1,
    queryFn: ({ pageParam, signal }) =>
      pageParam === 1
        ? startSearch(submitted!, signal)
        : nextSearchPage(
            {
              session_id: client.getQueryData<InfiniteData<SearchPage>>([
                'search-results',
                submitted!.request_id,
              ])!.pages[0].session_id,
              page: pageParam,
            },
            signal,
          ),
    getNextPageParam: (page) => (page.has_more ? page.page + 1 : undefined),
    placeholderData: keepPreviousData,
    staleTime: Infinity,
    gcTime: 30 * 60 * 1000,
    retry: false,
  });
  const displayed = !submitted
    ? undefined
    : results.data ||
      (results.isError
        ? client.getQueryData<InfiniteData<SearchPage>>(['search-results', previousRequest])
        : undefined);
  useEffect(() => {
    const inactive = client
      .getQueryCache()
      .findAll({ queryKey: ['search-results'] })
      .filter((query) => query.getObserversCount() === 0 && query.queryKey[1] !== previousRequest)
      .sort((a, b) => b.state.dataUpdatedAt - a.state.dataUpdatedAt);
    for (const query of inactive.slice(6))
      client.removeQueries({ queryKey: query.queryKey, exact: true });
  }, [client, submitted?.request_id, previousRequest]);
  const displayedPage = displayed?.pages.find((item) => item.page === page) || displayed?.pages[0];
  const rows = displayedPage?.items || [];
  const loadedCount =
    results.data?.pages.reduce((count, item) => count + (item.items?.length || 0), 0) || 0;
  const updating = results.isPlaceholderData || results.isPending;
  const expiry = results.data?.pages[0].expires_at_ms || 0;
  const expired = !!expiry && now >= expiry;
  const changedAccount =
    !!submitted &&
    !!accounts.data &&
    !available.some(
      (item) =>
        item.id === submitted.account_id &&
        item.credential_version === credentialVersion &&
        item.enabled &&
        item.has_cookie,
    );
  const invalidSession =
    results.isError && /(过期|凭据|请重新搜索|账号不可用)/.test(results.error.message);
  const current =
    !!submitted && !updating && !!results.data && !expired && !changedAccount && !invalidSession;
  useEffect(() => {
    if (!expiry) return;
    const timer = setTimeout(() => setNow(Date.now()), Math.max(0, expiry - Date.now() + 1));
    return () => clearTimeout(timer);
  }, [expiry]);
  const warnings = displayedPage?.warnings || [];
  const all = rows.length > 0 && rows.every((item) => selected.has(item.id));
  const some = rows.some((item) => selected.has(item.id));
  const prepare = useQuery({
    // A user-created, idempotent request survives page changes in the query cache.
    queryKey: ['search-prepare', work?.request?.request_id],
    enabled: !!work?.request && !work.jobID,
    staleTime: Infinity,
    gcTime: 30 * 60 * 1000,
    retry: false,
    queryFn: async () => {
      const input = work!.request!;
      const job = await prepareSearchNotes(input);
      client.setQueryData(['collection', job.id], job);
      if (input.note_ids?.length === 1) {
        searchWorkspace.prepared.set(input.session_id + ':' + input.note_ids[0], job.id);
        if (searchWorkspace.prepared.size > 200)
          searchWorkspace.prepared.delete(searchWorkspace.prepared.keys().next().value!);
      }
      void client.invalidateQueries({ queryKey: ['collections'] });
      return job;
    },
  });
  const effectiveWork = work ? { ...work, jobID: work.jobID || prepare.data?.id || '' } : null;
  useEffect(() => {
    searchWorkspace.work = work ? { ...work, jobID: work.jobID || prepare.data?.id || '' } : null;
  }, [work, prepare.data]);
  const canSearch =
    !!account && !!draft.keyword.trim() && !results.isFetching && !prepare.isFetching;
  function submit(next = draft) {
    const chosen =
      available.find((item) => item.id === next.account_id) ||
      (next.account_id ? undefined : account);
    if (!next.keyword.trim() || !chosen) return;
    if (results.data && !results.isPlaceholderData) setPreviousRequest(submitted!.request_id);
    setWork(null);
    setSelected(new Set());
    setPage(1);
    setLocalHit(false);
    setLocalHits(0);
    setNow(() => Date.now());
    setCredentialVersion(chosen.credential_version);
    const input = {
      ...next,
      keyword: next.keyword.trim(),
      account_id: chosen.id,
      request_id: crypto.randomUUID(),
    };
    setDraft({ ...next, keyword: input.keyword, account_id: chosen.id });
    setSubmitted(input);
    activeRequest.current = input.request_id;
    setRecent((values) =>
      [input.keyword, ...values.filter((value) => value !== input.keyword)].slice(0, 6),
    );
  }
  function filter(patch: Partial<SearchDraft>) {
    const next = { ...draft, ...patch };
    setDraft(next);
    if (submitted && next.keyword.trim() && account && !prepare.isFetching) submit(next);
  }
  function choose(id: string, checked: boolean) {
    setSelected((value) => {
      const next = new Set(value);
      if (checked && next.size < 200) next.add(id);
      if (!checked) next.delete(id);
      return next;
    });
  }
  function open(ids: string[], intent: 'preview' | 'download', title: string) {
    if (!current || !submitted || prepare.isFetching) return;
    const next: SearchWork = { jobID: '', noteIDs: ids, intent, title };
    const cached =
      ids.length === 1
        ? searchWorkspace.prepared.get(results.data!.pages[0].session_id + ':' + ids[0])
        : undefined;
    if (cached) {
      setWork({ ...next, jobID: cached });
      return;
    }
    const input = {
      session_id: results.data!.pages[0].session_id,
      note_ids: ids,
      request_id: crypto.randomUUID(),
    };
    setWork({ ...next, request: input });
  }
  function retryPrepare() {
    void prepare.refetch();
  }
  async function goPage(target: number) {
    if (!current || results.isFetching || prepare.isFetching || target < 1) return;
    if (results.data?.pages.some((item) => item.page === target)) {
      setPage(target);
      setLocalHit(true);
      setLocalHits((value) => value + 1);
      localCacheMetrics.hit('search');
      resultsAnchor.current?.scrollIntoView?.({ block: 'start' });
      return;
    }
    const requestID = submitted!.request_id;
    const response = await results.fetchNextPage();
    if (activeRequest.current !== requestID || response.isError || response.isFetching) return;
    if (response.data?.pages.some((item) => item.page === target)) {
      setPage(target);
      setLocalHit(false);
      resultsAnchor.current?.scrollIntoView?.({ block: 'start' });
    }
  }
  const disableActions = !current || prepare.isFetching || results.isFetchingNextPage;
  return (
    <div className="page workspace-page calm-page search-page">
      {submitted && (
        <div className="search-result-reset">
          <Tooltip title="清空搜索结果">
            <Button
              type="text"
              icon={<CloseOutlined />}
              aria-label="清空搜索结果"
              disabled={prepare.isFetching}
              onClick={() => {
                void client.cancelQueries({ queryKey: ['search-results', submitted.request_id] });
                setSubmitted(null);
                activeRequest.current = undefined;
                setPage(1);
                setSelected(new Set());
                setWork(null);
              }}
            />
          </Tooltip>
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
      {!accounts.isPending && !accounts.isError && !available.length && (
        <Alert
          className="workspace-alert"
          type="info"
          title="需要一个可用的搜索账号"
          action={<Button onClick={() => void navigate('/accounts')}>添加或校验账号</Button>}
        />
      )}
      <form
        className="search-composer"
        onSubmit={(event) => {
          event.preventDefault();
          if (canSearch) submit();
        }}
      >
        <Input
          size="large"
          prefix={<SearchOutlined />}
          aria-label="搜索关键词"
          placeholder="搜索作品"
          value={draft.keyword}
          maxLength={100}
          allowClear
          onChange={(event) => setDraft({ ...draft, keyword: event.target.value })}
        />
        <Select
          aria-label="搜索平台"
          value={platform}
          disabled={prepare.isFetching}
          options={[
            { value: Platform.XHS, label: '小红书' },
            { value: Platform.Douyin, label: '抖音' },
          ]}
          onChange={(value) => {
            void client.cancelQueries({ queryKey: ['search-results'] });
            searchWorkspace.platform = value;
            setPlatform(value);
            setDraft({ ...draft, account_id: '', sort: 'general' });
            setSubmitted(null);
            activeRequest.current = undefined;
            setPreviousRequest('');
            setSelected(new Set());
            setWork(null);
            setPage(1);
            searchWorkspace.prepared.clear();
          }}
        />
        <Select
          aria-label="搜索账号"
          value={account?.id}
          placeholder="选择搜索账号"
          loading={accounts.isPending}
          disabled={prepare.isFetching}
          onChange={(id) => setDraft({ ...draft, account_id: id })}
          options={available.map((item) => ({
            value: item.id,
            label: (
              <span className="search-account-option">
                <UserAvatar url={item.avatar_url} name={item.nickname || item.name} size={22} />
                <span>
                  {item.nickname || item.name}
                  {item.is_default ? ' · 默认' : ''}
                </span>
              </span>
            ),
          }))}
        />
        <div className="search-command">
          <Button
            size="large"
            type="primary"
            htmlType="submit"
            icon={<SearchOutlined />}
            loading={results.isFetching && !results.isFetchingNextPage}
            disabled={!canSearch}
          >
            搜索
          </Button>
          <Tooltip title="取消搜索请求">
            <Button
              aria-label="取消搜索请求"
              icon={<StopOutlined />}
              disabled={!results.isFetching}
              onClick={() =>
                void client.cancelQueries({ queryKey: ['search-results', submitted?.request_id] })
              }
            />
          </Tooltip>
        </div>
      </form>
      <div className="search-filters" aria-label="搜索筛选">
        <Segmented
          aria-label="搜索笔记类型"
          value={draft.kind}
          disabled={prepare.isFetching || results.isFetching}
          options={[
            { label: '全部', value: 0 },
            { label: '视频', value: 1 },
            { label: '图文', value: 2 },
          ]}
          onChange={(value) => filter({ kind: value })}
        />
        <label>
          排序
          <Select
            aria-label="搜索排序"
            value={draft.sort}
            options={sortOptions}
            disabled={prepare.isFetching || results.isFetching}
            onChange={(sort) => filter({ sort })}
          />
        </label>
        <label>
          时间
          <Select
            aria-label="发布时间筛选"
            value={draft.time}
            options={timeOptions}
            disabled={prepare.isFetching || results.isFetching}
            onChange={(time) => filter({ time })}
          />
        </label>
        <Select
          aria-label="搜索范围"
          value={draft.range}
          options={rangeOptions}
          disabled={prepare.isFetching || results.isFetching}
          onChange={(range) => filter({ range })}
        />
      </div>
      {submitted && (
        <div className="search-applied-query">
          <strong>{submitted.keyword}</strong>
          <span>
            {sortOptions.find((option) => option.value === submitted.sort)?.label} ·{' '}
            {timeOptions.find((option) => option.value === submitted.time)?.label}
          </span>
          <span>
            {accounts.data?.find((account) => account.id === submitted.account_id)?.nickname ||
              accounts.data?.find((account) => account.id === submitted.account_id)?.name ||
              '搜索账号'}
          </span>
        </div>
      )}
      {!submitted && recent.length > 0 && (
        <div className="search-recent">
          <span>最近搜索</span>
          {recent.map((keyword) => (
            <Button
              key={keyword}
              type="text"
              size="small"
              onClick={() => submit({ ...draft, keyword })}
            >
              {keyword}
            </Button>
          ))}
          <Tooltip title="清除最近搜索">
            <Button
              type="text"
              size="small"
              icon={<CloseOutlined />}
              aria-label="清除最近搜索"
              onClick={() => setRecent([])}
            />
          </Tooltip>
        </div>
      )}
      {submitted && (
        <div ref={resultsAnchor} className="search-selection-bar">
          <Checkbox
            aria-label="全选本页搜索结果"
            disabled={disableActions || !rows.length}
            checked={all}
            indeterminate={some && !all}
            onChange={(event) =>
              setSelected((value) => {
                const next = new Set(value);
                for (const item of rows) {
                  if (event.target.checked && next.size < 200) next.add(item.id);
                  if (!event.target.checked) next.delete(item.id);
                }
                return next;
              })
            }
          >
            全选本页
          </Checkbox>
          <span>
            {updating
              ? '正在搜索…'
              : !results.data && rows.length > 0
                ? '前次结果 · ' + rows.length + ' 条'
                : '本页 ' + rows.length + ' 条 · 已加载 ' + loadedCount + ' 条'}
            {selected.size > 0 ? ' · 已选 ' + selected.size + ' 条' : ''}
            {selected.size >= 200 ? ' · 最多200条' : ''}
          </span>
          {!!selected.size && (
            <Tooltip title="清除选择">
              <Button
                type="text"
                icon={<CloseOutlined />}
                aria-label="清除搜索选择"
                disabled={disableActions}
                onClick={() => setSelected(new Set())}
              />
            </Tooltip>
          )}
          <Button
            type="primary"
            icon={<DownloadOutlined />}
            disabled={disableActions || !selected.size}
            onClick={() => open([...selected], 'download', selected.size + ' 条笔记')}
          >
            下载所选 {selected.size} 条
          </Button>
        </div>
      )}
      {submitted && (expired || changedAccount) && (
        <Alert
          className="workspace-alert"
          type="warning"
          title={changedAccount ? '搜索账号已改变，请重新搜索' : '搜索会话已过期，请重新搜索'}
          action={<Button onClick={() => submit()}>重新搜索</Button>}
        />
      )}
      {results.isError && submitted && (
        <Alert
          className="workspace-alert"
          type="error"
          title="搜索失败"
          description={results.error.message}
          action={
            <Button
              icon={<ReloadOutlined />}
              onClick={() => {
                if (
                  results.isFetchNextPageError &&
                  !/(过期|凭据|请重新搜索)/.test(results.error.message)
                )
                  void goPage(page + 1);
                else submit();
              }}
            >
              {/(过期|凭据|请重新搜索)/.test(results.error.message) ? '重新搜索' : '重试'}
            </Button>
          }
        />
      )}
      {warnings.length > 0 && (
        <Alert
          className="workspace-alert"
          type="warning"
          title={warnings.length + ' 项搜索结果异常'}
          description={warnings.join('；')}
        />
      )}
      {!submitted ? (
        <WorkspaceEmpty icon={<SearchOutlined />} title="暂无搜索结果" description="" />
      ) : results.isPending && !rows.length && results.isFetching ? (
        <div className="search-grid">
          {Array.from({ length: 8 }, (_, index) => (
            <div className="search-card-skeleton" key={index}>
              <Skeleton.Image active />
              <Skeleton active title paragraph={{ rows: 1 }} />
            </div>
          ))}
        </div>
      ) : rows.length ? (
        <div className={'search-grid' + (updating ? ' is-updating' : '')} aria-busy={updating}>
          {rows.map((item) => (
            <NoteSummaryCard
              platform={displayedPage?.platform ?? platform}
              accountID={submitted?.account_id}
              onWarmUp={preloadWorkDrawer}
              key={item.id}
              item={item}
              checked={selected.has(item.id)}
              disabled={disableActions}
              selectionDisabled={disableActions || (selected.size >= 200 && !selected.has(item.id))}
              onChoose={(checked) => choose(item.id, checked)}
              onPreview={() => open([item.id], 'preview', item.title || '无标题笔记')}
              onDownload={() => open([item.id], 'download', item.title || '无标题笔记')}
            />
          ))}
        </div>
      ) : !results.isError ? (
        <WorkspaceEmpty icon={<SearchOutlined />} title="没有找到匹配的笔记" description="" />
      ) : null}
      {submitted && !!displayedPage && (
        <nav className="search-pagination" aria-label="搜索结果分页">
          <div className="search-pagination-meta">
            <span>{localHit ? '本地缓存' : displayedPage.cache_hit ? '后端缓存' : '接口获取'}</span>
            <SearchCacheDetails localHits={localHits} page={displayedPage} />
          </div>
          <div className="search-pagination-controls">
            <Button
              icon={<LeftOutlined />}
              aria-label="上一页搜索结果"
              disabled={!current || page <= 1 || results.isFetching || prepare.isFetching}
              onClick={() => void goPage(page - 1)}
            >
              上一页
            </Button>
            <span className="search-page-number" aria-live="polite">
              第 {displayedPage.page} 页
            </span>
            <Tooltip
              title={
                results.data?.pages.some((item) => item.page === page + 1)
                  ? '读取已加载页面'
                  : displayedPage.has_more
                    ? '请求下一页'
                    : '没有更多结果'
              }
            >
              <Button
                icon={<RightOutlined />}
                aria-label="下一页搜索结果"
                loading={results.isFetchingNextPage}
                disabled={
                  !current ||
                  results.isFetching ||
                  prepare.isFetching ||
                  !(
                    results.data?.pages.some((item) => item.page === page + 1) ||
                    displayedPage.has_more
                  )
                }
                onClick={() => void goPage(page + 1)}
              >
                下一页
              </Button>
            </Tooltip>
          </div>
        </nav>
      )}
      {current && displayedPage?.limit_reason && (
        <Alert type="info" title={displayedPage.limit_reason} />
      )}
      {current && !displayedPage?.has_more && rows.length > 0 && !displayedPage?.limit_reason && (
        <p className="search-end">没有更多搜索结果</p>
      )}
      <Drawer
        title={
          work?.intent === 'download' ? '下载 · ' + work.title : '预览 · ' + (work?.title || '笔记')
        }
        size={work?.intent === 'download' ? 560 : 760}
        open={!!work}
        onClose={() => setWork(null)}
        destroyOnHidden
      >
        {work && (
          <Suspense fallback={<Skeleton active paragraph={{ rows: 5 }} />}>
            <SearchWorkContents
              work={effectiveWork}
              preparing={prepare.isFetching && !effectiveWork?.jobID}
              error={prepare.isError ? prepare.error.message : ''}
              onRetry={retryPrepare}
              onDownload={() => {
                if (effectiveWork) setWork({ ...effectiveWork, intent: 'download' });
              }}
            />
          </Suspense>
        )}
      </Drawer>
    </div>
  );
}

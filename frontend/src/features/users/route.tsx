import { lazy, Suspense, useEffect, useRef, useState } from 'react';
import {
  Alert,
  App,
  Button,
  Checkbox,
  Drawer,
  Input,
  Select,
  Skeleton,
  Tabs,
  Typography,
} from 'antd';
import { SafeTooltip as Tooltip } from '@/shared/components/SafeTooltip';
import {
  UserOutlined,
  DownloadOutlined,
  ReloadOutlined,
  LeftOutlined,
  RightOutlined,
  DatabaseOutlined,
  ExportOutlined,
  CloseOutlined,
  StopOutlined,
} from '@ant-design/icons';
import {
  useInfiniteQuery,
  useQuery,
  useQueryClient,
  type InfiniteData,
} from '@tanstack/react-query';
import { useNavigate, useSearchParams } from 'react-router';
import {
  AccountStatus,
  Platform,
  UserListKind,
  type Account,
  type UserInput,
  type UserPage,
} from '@/shared/contracts';
import { platformShortLabels } from '@/shared/contracts/labels';
import { detectPlatform } from '@/shared/lib/platform';
import { isUserID } from '@/shared/navigation/user-space-target';
import { WorkspaceEmpty } from '@/shared/components/Workspace';
import { UserAvatar } from '@/shared/components/UserAvatar';
import { NoteSummaryCard } from '@/shared/components/NoteSummaryCard';
import { localCacheMetrics } from '@/shared/cache-observability';
import { openAuthorProfile } from '@/shared/bridge';
import { listAccounts } from '@/features/accounts/api';
import type { SearchWork } from '@/features/search/state';
import { getUserProfile, startUserList, nextUserPage, prepareUserNotes } from './api';
import {
  listContext,
  userContext,
  preparedUsers,
  saveUserContext,
  saveListContext,
  type ListKind,
  type UserRequest,
} from './state';
const WorkContents = lazy(() =>
  import('@/features/search/SearchWorkContents').then((m) => ({ default: m.SearchWorkContents })),
);

export function Component() {
  const [params] = useSearchParams();
  const entryUser = params.get('user') || '';
  const entryAccount = params.get('account') || '';
  const accounts = useQuery({
    queryKey: ['accounts'],
    queryFn: ({ signal }) => listAccounts(signal),
  });
  if (entryUser && accounts.isPending)
    return (
      <div className="page workspace-page">
        <Skeleton avatar active />
      </div>
    );
  const entryPlatform = detectPlatform(entryUser);
  const available = (accounts.data || [])
    .filter(readyAccount)
    .filter((a) => entryPlatform === Platform.Unknown || a.platform === entryPlatform);
  const initialAccount = entryAccount
    ? available.find((a) => a.id === entryAccount)
    : available.find((a) => a.is_default) || available[0];
  return (
    <UserWorkspace
      key={entryUser + ':' + entryAccount}
      entryUser={entryUser}
      entryAccount={entryAccount}
      initialAccount={initialAccount}
    />
  );
}
function readyAccount(a: Account) {
  return (
    a.enabled &&
    a.has_cookie &&
    ![
      AccountStatus.Expired,
      AccountStatus.Restricted,
      AccountStatus.Disabled,
      AccountStatus.Error,
    ].includes(a.status)
  );
}
function UserWorkspace({
  entryUser,
  entryAccount,
  initialAccount,
}: {
  entryUser: string;
  entryAccount: string;
  initialAccount?: Account;
}) {
  const contextKey = entryUser + ':' + entryAccount;
  const [saved] = useState(() => userContext(contextKey, entryUser, entryAccount));
  const [draft, setDraft] = useState(saved.draft);
  const [accountID, setAccountID] = useState(saved.accountID);
  const [request, setRequest] = useState<UserRequest | null>(
    () =>
      saved.request ||
      (isUserID(entryUser) && initialAccount
        ? {
            userURL: saved.draft || entryUser,
            accountID: initialAccount.id,
            version: initialAccount.credential_version,
            requestID: crypto.randomUUID(),
            refresh: false,
          }
        : null),
  );
  const [kind, setKind] = useState<ListKind>(saved.kind);
  const navigate = useNavigate();
  const client = useQueryClient();
  const { message } = App.useApp();
  const accounts = useQuery({
    queryKey: ['accounts'],
    queryFn: ({ signal }) => listAccounts(signal),
  });
  // The access account must belong to the platform the link points at, so the
  // picker narrows as soon as the platform is recognisable.
  const platform = detectPlatform(draft.trim() || saved.draft);
  const usable = (accounts.data || []).filter(
    (a) =>
      a.enabled &&
      a.has_cookie &&
      ![
        AccountStatus.Expired,
        AccountStatus.Restricted,
        AccountStatus.Disabled,
        AccountStatus.Error,
      ].includes(a.status),
  );
  const available =
    platform === Platform.Unknown ? usable : usable.filter((a) => a.platform === platform);
  // Only name the platform in the picker when more than one is on offer.
  const mixedPlatforms = new Set(usable.map((a) => a.platform)).size > 1;
  const chosen =
    available.find((a) => a.id === accountID) ||
    (!accountID ? available.find((a) => a.is_default) || available[0] : undefined);
  // Switching to a platform that has no collected tab must not leave the page
  // asking for one; deriving the effective kind beats syncing state in an effect.
  const activeKind =
    (platform === Platform.Kuaishou || platform === Platform.Douyin) &&
    kind === UserListKind.Collected
      ? UserListKind.Posted
      : kind;
  useEffect(() => {
    saveUserContext(contextKey, { draft, accountID, request, kind });
  }, [contextKey, draft, accountID, request, kind]);
  useEffect(() => {
    const inactive = client
      .getQueryCache()
      .findAll({ queryKey: ['user-profile'] })
      .filter((q) => q.getObserversCount() === 0)
      .sort((a, b) => b.state.dataUpdatedAt - a.state.dataUpdatedAt);
    for (const query of inactive.slice(7))
      client.removeQueries({ queryKey: query.queryKey, exact: true });
  }, [client, request?.requestID]);
  const profile = useQuery({
    queryKey: ['user-profile', request?.requestID],
    enabled: !!request,
    retry: false,
    staleTime: Infinity,
    gcTime: 1800000,
    queryFn: ({ signal }) =>
      getUserProfile(
        {
          account_id: request!.accountID,
          credential_version: request!.version,
          user_url: request!.userURL,
          refresh: request!.refresh,
        },
        signal,
      ),
  });
  function openUser(id = chosen?.id, refresh = false, userURL = draft) {
    const account = available.find((a) => a.id === id);
    if (!userURL.trim() || !account) return;
    setAccountID(account.id);
    setRequest({
      userURL: userURL.trim(),
      accountID: account.id,
      version: account.credential_version,
      requestID: crypto.randomUUID(),
      refresh,
    });
  }
  return (
    <div className="page workspace-page calm-page search-page user-space-page">
      <form
        className="search-composer user-composer"
        onSubmit={(e) => {
          e.preventDefault();
          openUser();
        }}
      >
        <Input
          aria-label="用户主页链接或用户ID"
          placeholder="小红书、快手或抖音主页链接 / 小红书或快手用户 ID"
          prefix={<UserOutlined />}
          value={draft}
          maxLength={8192}
          allowClear
          onChange={(e) => setDraft(e.target.value)}
        />
        <Select
          aria-label="用户空间访问账号"
          placeholder={!available.length && usable.length ? '这个平台还没有账号' : '选择访问账号'}
          value={chosen?.id}
          loading={accounts.isPending}
          options={available.map((a) => ({
            value: a.id,
            label:
              (mixedPlatforms ? platformShortLabels[a.platform] + ' · ' : '') +
              (a.nickname || a.name),
          }))}
          onChange={(id) => {
            setAccountID(id);
            if (request) openUser(id, false, request.userURL);
          }}
        />
        <Button
          htmlType="submit"
          type="primary"
          icon={<UserOutlined />}
          loading={profile.isFetching}
          disabled={!chosen || !draft.trim()}
        >
          打开用户空间
        </Button>
      </form>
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
          type="info"
          title="需要一个可用的访问账号"
          action={<Button onClick={() => void navigate('/accounts')}>添加或校验账号</Button>}
        />
      )}
      {!request ? (
        <WorkspaceEmpty icon={<UserOutlined />} title="暂无用户笔记" description="" />
      ) : (
        <>
          <section className="user-profile-band" aria-label="用户资料">
            {profile.isPending ? (
              <Skeleton avatar active paragraph={{ rows: 1 }} />
            ) : profile.isError ? (
              <Alert
                type="warning"
                title="用户资料加载失败"
                description={profile.error.message}
                action={<Button onClick={() => void profile.refetch()}>重试资料</Button>}
              />
            ) : (
              <>
                <UserAvatar
                  url={profile.data.user.avatar_url}
                  name={profile.data.user.nickname || '用户'}
                  size={64}
                />
                <div className="user-profile-copy">
                  <h2>{profile.data.user.nickname || '用户'}</h2>
                  <Typography.Text type="secondary" copyable={{ text: profile.data.user.id }}>
                    {profile.data.user.id}
                  </Typography.Text>
                  {profile.data.user.description && <p>{profile.data.user.description}</p>}
                </div>
                <Tooltip title="在浏览器打开主页">
                  <Button
                    type="text"
                    icon={<ExportOutlined />}
                    aria-label="在浏览器打开用户主页"
                    onClick={() =>
                      void openAuthorProfile(profile.data.user.id, profile.data.platform).catch(
                        (error: Error) => message.error(error.message || '无法打开用户主页'),
                      )
                    }
                  />
                </Tooltip>
              </>
            )}
            <Tooltip title="刷新用户空间">
              <Button
                icon={<ReloadOutlined />}
                aria-label="刷新用户空间"
                onClick={() => openUser(request.accountID, true, request.userURL)}
              />
            </Tooltip>
          </section>
          <Tabs
            activeKey={String(activeKind)}
            onChange={(value) => setKind(Number(value) as ListKind)}
            items={[
              {
                key: String(UserListKind.Posted),
                label: platform !== Platform.XHS ? '作品' : '发布笔记',
              },
              // Kuaishou has no collected listing this client can read, so the
              // tab is not offered instead of failing after it is opened.
              ...(platform !== Platform.XHS
                ? []
                : [{ key: String(UserListKind.Collected), label: '收藏笔记' }]),
            ]}
          />
          <UserList
            key={request.requestID + ':' + activeKind}
            input={{
              account_id: request.accountID,
              credential_version: request.version,
              request_id: request.requestID,
              user_url: request.userURL,
              kind: activeKind,
            }}
            version={request.version}
            onRefresh={() => openUser(request.accountID, true, request.userURL)}
          />
        </>
      )}
    </div>
  );
}
function UserList({
  input,
  version,
  onRefresh,
}: {
  input: UserInput;
  version: number;
  onRefresh: () => void;
}) {
  const kind = input.kind as ListKind;
  const contextKey = input.request_id + ':' + kind;
  const [saved] = useState(() => listContext(contextKey));
  const [page, setPage] = useState(saved.page);
  const [selected, setSelected] = useState(() => new Set(saved.selected));
  const [localHit, setLocalHit] = useState(saved.localHit);
  const [work, setWork] = useState<SearchWork | null>(saved.work);
  const [now, setNow] = useState(Date.now);
  const anchor = useRef<HTMLDivElement>(null);
  const client = useQueryClient();
  const navigate = useNavigate();
  const queryKey = ['user-results', input.request_id, kind];
  const accounts = useQuery({
    queryKey: ['accounts'],
    queryFn: ({ signal }) => listAccounts(signal),
  });
  const account = accounts.data?.find((a) => a.id === input.account_id);
  const changed =
    !!accounts.data &&
    (!account ||
      account.credential_version !== version ||
      !account.enabled ||
      !account.has_cookie ||
      [
        AccountStatus.Expired,
        AccountStatus.Restricted,
        AccountStatus.Disabled,
        AccountStatus.Error,
      ].includes(account.status));
  const results = useInfiniteQuery({
    queryKey,
    initialPageParam: 1,
    retry: false,
    staleTime: Infinity,
    gcTime: 1800000,
    queryFn: ({ signal, pageParam }) =>
      pageParam === 1
        ? startUserList(input, signal)
        : nextUserPage(
            {
              session_id:
                client.getQueryData<InfiniteData<UserPage>>(queryKey)!.pages[0].session_id,
              page: pageParam,
            },
            signal,
          ),
    getNextPageParam: (p) => (p.has_more ? p.page + 1 : undefined),
  });
  useEffect(() => {
    const inactive = client
      .getQueryCache()
      .findAll({ queryKey: ['user-results'] })
      .filter((q) => q.getObserversCount() === 0)
      .sort((a, b) => b.state.dataUpdatedAt - a.state.dataUpdatedAt);
    for (const query of inactive.slice(7))
      client.removeQueries({ queryKey: query.queryKey, exact: true });
  }, [client, input.request_id, kind]);
  const currentPage = results.data?.pages.find((p) => p.page === page) || results.data?.pages[0];
  const rows = currentPage?.items || [];
  const expiry = results.data?.pages[0].expires_at_ms || 0;
  const expired = !!expiry && now >= expiry;
  const invalid =
    results.isError && /(过期|凭据|刷新用户空间|账号不可用)/.test(results.error.message);
  useEffect(() => {
    if (!expiry) return;
    const timer = setTimeout(() => setNow(Date.now()), Math.max(0, expiry - Date.now() + 1));
    return () => clearTimeout(timer);
  }, [expiry]);
  const prepare = useQuery({
    queryKey: ['user-prepare', work?.request?.request_id],
    enabled: !!work?.request && !work.jobID,
    staleTime: Infinity,
    gcTime: 1800000,
    retry: false,
    queryFn: async () => {
      const request = work!.request!;
      const job = await prepareUserNotes(request);
      client.setQueryData(['collection', job.id], job);
      if (request.note_ids?.length === 1) {
        preparedUsers.set(request.session_id + ':' + request.note_ids[0], job.id);
        if (preparedUsers.size > 200) preparedUsers.delete(preparedUsers.keys().next().value!);
      }
      void client.invalidateQueries({ queryKey: ['collections'] });
      return job;
    },
  });
  const effectiveWork = work ? { ...work, jobID: work.jobID || prepare.data?.id || '' } : null;
  const invalidPrepare =
    prepare.isError && /(过期|凭据|刷新用户空间|账号不可用)/.test(prepare.error.message);
  useEffect(() => {
    saveListContext(contextKey, {
      page,
      selected,
      localHit,
      work: work ? { ...work, jobID: work.jobID || prepare.data?.id || '' } : null,
    });
  }, [contextKey, page, selected, localHit, work, prepare.data]);
  const disabled =
    !results.data ||
    expired ||
    changed ||
    invalid ||
    invalidPrepare ||
    results.isFetching ||
    prepare.isFetching;
  function choose(id: string, checked: boolean) {
    setSelected((old) => {
      const next = new Set(old);
      if (checked && next.size < 200) next.add(id);
      if (!checked) next.delete(id);
      return next;
    });
  }
  function open(ids: string[], intent: 'preview' | 'download', title: string) {
    if (disabled || !currentPage) return;
    const jobID =
      ids.length === 1 ? preparedUsers.get(currentPage.session_id + ':' + ids[0]) || '' : '';
    setWork({
      noteIDs: ids,
      intent,
      title,
      jobID,
      ...(jobID
        ? {}
        : {
            request: {
              session_id: currentPage.session_id,
              note_ids: ids,
              request_id: crypto.randomUUID(),
            },
          }),
    });
  }
  async function goPage(target: number) {
    if (disabled || target < 1) return;
    if (results.data?.pages.some((p) => p.page === target)) {
      setPage(target);
      setLocalHit(true);
      localCacheMetrics.hit(kind === UserListKind.Posted ? 'posted' : 'collected');
      anchor.current?.scrollIntoView?.({ block: 'start' });
      return;
    }
    const response = await results.fetchNextPage();
    if (!response.isError && response.data?.pages.some((p) => p.page === target)) {
      setPage(target);
      setLocalHit(false);
      anchor.current?.scrollIntoView?.({ block: 'start' });
    }
  }
  const all = rows.length > 0 && rows.every((row) => selected.has(row.id));
  const some = rows.some((row) => selected.has(row.id));
  const loaded = results.data?.pages.reduce((n, p) => n + (p.items?.length || 0), 0) || 0;
  return (
    <>
      <div className="search-selection-bar" ref={anchor}>
        <Checkbox
          aria-label="全选本页用户笔记"
          disabled={disabled || !rows.length}
          checked={all}
          indeterminate={some && !all}
          onChange={(event) =>
            setSelected((old) => {
              const next = new Set(old);
              for (const row of rows) {
                if (event.target.checked && next.size < 200) next.add(row.id);
                if (!event.target.checked) next.delete(row.id);
              }
              return next;
            })
          }
        >
          全选本页
        </Checkbox>
        <span>
          本页 {rows.length} 条 · 已加载 {loaded} 条
          {currentPage?.total != null ? ' · 平台总数 ' + currentPage.total + ' 条' : ''}
          {selected.size ? ' · 已选 ' + selected.size + ' 条' : ''}
          {selected.size >= 200 ? ' · 最多200条' : ''}
        </span>
        {selected.size > 0 && (
          <Tooltip title="清除选择">
            <Button
              type="text"
              icon={<CloseOutlined />}
              aria-label="清除用户笔记选择"
              disabled={disabled}
              onClick={() => setSelected(new Set())}
            />
          </Tooltip>
        )}
        <Button
          type="primary"
          icon={<DownloadOutlined />}
          aria-label={'下载所选 ' + selected.size + ' 条'}
          disabled={disabled || !selected.size}
          onClick={() => open([...selected], 'download', selected.size + ' 条笔记')}
        >
          下载所选 {selected.size} 条
        </Button>
      </div>
      {(expired || changed || invalidPrepare) && (
        <Alert
          className="workspace-alert"
          type="warning"
          title={changed ? '访问账号已改变，请刷新用户空间' : '用户列表会话已过期，请刷新用户空间'}
          action={<Button onClick={onRefresh}>刷新用户空间</Button>}
        />
      )}
      {results.isError && (
        <Alert
          className="workspace-alert"
          type="error"
          title={kind === UserListKind.Collected ? '收藏列表加载失败' : '发布笔记加载失败'}
          description={results.error.message}
          action={
            <Button
              icon={<ReloadOutlined />}
              aria-label="重试用户列表"
              onClick={() => {
                if (invalid) onRefresh();
                else if (results.isFetchNextPageError) void goPage(page + 1);
                else void results.refetch();
              }}
            >
              {invalid ? '刷新用户空间' : '重试'}
            </Button>
          }
        />
      )}
      {!!currentPage?.warnings?.length && (
        <Alert
          className="workspace-alert"
          type="warning"
          title="部分列表字段异常"
          description={currentPage.warnings.join('；')}
        />
      )}
      {results.isPending && !results.isFetching ? (
        <Alert
          className="workspace-alert"
          type="info"
          title="列表请求已取消"
          action={<Button onClick={() => void results.refetch()}>重新加载列表</Button>}
        />
      ) : results.isPending ? (
        <div className="search-grid">
          {Array.from({ length: 8 }, (_, i) => (
            <div className="search-card-skeleton" key={i}>
              <Skeleton.Image active />
              <Skeleton active paragraph={{ rows: 1 }} />
            </div>
          ))}
        </div>
      ) : rows.length ? (
        <div className="search-grid" aria-busy={results.isFetchingNextPage}>
          {rows.map((row) => (
            <NoteSummaryCard
              platform={currentPage?.platform}
              key={row.id}
              item={row}
              prefix="用户"
              accountID={input.account_id}
              checked={selected.has(row.id)}
              disabled={disabled}
              selectionDisabled={disabled || (selected.size >= 200 && !selected.has(row.id))}
              onChoose={(checked) => choose(row.id, checked)}
              onPreview={() => open([row.id], 'preview', row.title || '无标题笔记')}
              onDownload={() => open([row.id], 'download', row.title || '无标题笔记')}
            />
          ))}
        </div>
      ) : !results.isError ? (
        <WorkspaceEmpty
          icon={<UserOutlined />}
          title={
            loaded > 0
              ? '本页暂无新增笔记'
              : currentPage?.warnings?.length
                ? '本页没有可展示的笔记'
                : kind === UserListKind.Collected
                  ? '暂无可见收藏笔记'
                  : '暂无发布笔记'
          }
          description=""
        />
      ) : null}
      <nav className="search-pagination" aria-label="用户笔记分页">
        <div className="search-pagination-meta">
          <span>
            {currentPage
              ? localHit
                ? '本地缓存'
                : currentPage.cache_hit
                  ? '后端缓存'
                  : '接口获取'
              : '尚未加载'}
          </span>
          <Tooltip title="查看缓存指标">
            <Button
              type="text"
              icon={<DatabaseOutlined />}
              aria-label="查看用户缓存指标"
              onClick={() => void navigate('/settings?section=cache')}
            />
          </Tooltip>
        </div>
        <div className="search-pagination-controls">
          <Button
            icon={<LeftOutlined />}
            aria-label="上一页用户笔记"
            disabled={disabled || page <= 1}
            onClick={() => void goPage(page - 1)}
          >
            上一页
          </Button>
          <span className="search-page-number" aria-live="polite">
            第 {currentPage?.page || page} 页
          </span>
          <Button
            icon={<RightOutlined />}
            aria-label="下一页用户笔记"
            loading={results.isFetchingNextPage}
            disabled={
              disabled ||
              !(results.data?.pages.some((p) => p.page === page + 1) || currentPage?.has_more)
            }
            onClick={() => void goPage(page + 1)}
          >
            下一页
          </Button>
          <Tooltip title="取消列表请求">
            <Button
              type="text"
              icon={<StopOutlined />}
              aria-label="取消用户列表请求"
              disabled={!results.isFetching}
              onClick={() => void client.cancelQueries({ queryKey })}
            />
          </Tooltip>
        </div>
      </nav>
      {currentPage?.limit_reason && <Alert type="info" title={currentPage.limit_reason} />}
      {currentPage && !currentPage.has_more && rows.length > 0 && !currentPage.limit_reason && (
        <p className="search-end">没有更多笔记</p>
      )}
      <Drawer
        title={(work?.intent === 'download' ? '下载 · ' : '预览 · ') + (work?.title || '笔记')}
        size={work?.intent === 'download' ? 560 : 760}
        open={!!work}
        onClose={() => setWork(null)}
        destroyOnHidden
      >
        {work && (
          <Suspense fallback={<Skeleton active paragraph={{ rows: 5 }} />}>
            <WorkContents
              work={effectiveWork}
              preparing={prepare.isFetching && !effectiveWork?.jobID}
              error={prepare.isError ? prepare.error.message : ''}
              onRetry={() => void prepare.refetch()}
              onDownload={() => {
                if (effectiveWork) setWork({ ...effectiveWork, intent: 'download' });
              }}
              downloadDraftKey={'user-download:' + currentPage?.session_id}
            />
          </Suspense>
        )}
      </Drawer>
    </>
  );
}

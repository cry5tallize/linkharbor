import { useEffect, useState } from 'react';
import { Alert, App, Button, Skeleton, Tooltip } from 'antd';
import {
  ArrowRightOutlined,
  DownloadOutlined,
  FolderOpenOutlined,
  LinkOutlined,
  ReloadOutlined,
  SearchOutlined,
  UserOutlined,
} from '@ant-design/icons';
import { Link, useNavigate } from 'react-router';
import { useMutation, useQuery } from '@tanstack/react-query';
import { getWorkspaceSnapshot, openDownloadDirectory } from '@/shared/bridge';
import {
  AccountStatus,
  DownloadState,
  HighlightKind,
  type WorkspaceHighlight,
} from '@/shared/contracts';
import { listAccounts } from '@/features/accounts/api';
import { NoteCover } from '@/shared/components/NoteCover';
import { AuthorLink } from '@/shared/components/AuthorLink';
import { states } from '@/features/downloads/labels';
import { collectionStates } from '@/features/parsing/labels';
import { parseStates, formatTime, formatBytes } from '@/features/notes/labels';
import { useDownloadMetrics, useDownloadConnection } from '@/features/downloads/progress-store';

function localDay() {
  const start = new Date();
  start.setHours(0, 0, 0, 0);
  const end = new Date(start);
  end.setDate(end.getDate() + 1);
  return { day_start_ms: start.getTime(), day_end_ms: end.getTime() };
}
function target(item: WorkspaceHighlight) {
  return item.kind === HighlightKind.Download
    ? '/downloads?group=all&task=' + encodeURIComponent(item.id)
    : item.kind === HighlightKind.ParseGroup
      ? '/parse?job=' + encodeURIComponent(item.id)
      : item.snapshot_id
        ? '/notes/' + item.note_id + '?snapshot=' + item.snapshot_id
        : '/parse?legacy=' + encodeURIComponent(item.id);
}
function highlightState(item: WorkspaceHighlight) {
  return item.kind === HighlightKind.Download
    ? states[item.download_state]?.label
    : item.kind === HighlightKind.ParseGroup
      ? collectionStates[item.collection_state]?.label
      : parseStates[item.parse_state]?.label;
}
export function Component() {
  const navigate = useNavigate();
  const { message } = App.useApp();
  const [day, setDay] = useState(localDay);
  useEffect(() => {
    const update = () => setDay(localDay());
    const timer = setTimeout(update, Math.max(1, day.day_end_ms - Date.now() + 1));
    document.addEventListener('visibilitychange', update);
    return () => {
      clearTimeout(timer);
      document.removeEventListener('visibilitychange', update);
    };
  }, [day.day_end_ms]);
  const query = useQuery({
    queryKey: ['workspace', day.day_start_ms, day.day_end_ms],
    queryFn: ({ signal }) => getWorkspaceSnapshot(day, signal),
    staleTime: 10000,
    retry: false,
    refetchInterval: (q) => (q.state.data?.counts.parse_active && !document.hidden ? 5000 : false),
  });
  const accounts = useQuery({
    queryKey: ['accounts'],
    queryFn: ({ signal }) => listAccounts(signal),
    staleTime: 30000,
  });
  const defaultAccount = accounts.data?.find((a) => a.is_default);
  const usable = accounts.data?.some(
    (a) =>
      a.enabled &&
      a.has_cookie &&
      ![
        AccountStatus.Disabled,
        AccountStatus.Expired,
        AccountStatus.Restricted,
        AccountStatus.Error,
      ].includes(a.status),
  );
  const metrics = useDownloadMetrics();
  const connected = useDownloadConnection();
  const open = useMutation({
    mutationFn: openDownloadDirectory,
    onError: (error: Error) => void message.error(error.message),
  });
  const snapshot = query.data;
  const links = [
    { label: '本地笔记', value: snapshot?.counts.note_total, to: '/notes' },
    { label: '进行中任务', value: snapshot?.counts.download_active, to: '/downloads?group=active' },
    {
      label: '需处理下载',
      value: snapshot?.counts.download_attention,
      to: '/downloads?group=attention',
    },
    {
      label: '今日完成',
      value: snapshot?.counts.download_today_succeeded,
      to:
        '/downloads?group=finished&state=' +
        DownloadState.Succeeded +
        '&since=' +
        day.day_start_ms +
        '&until=' +
        day.day_end_ms,
    },
  ];
  return (
    <div className="page workspace-page home-page" aria-label="工作空间概览">
      <section className="home-overview" aria-label="业务指标">
        {links.map((item) => (
          <Link key={item.label} to={item.to} className="home-metric">
            <span>{item.label}</span>
            <strong>{item.value ?? '—'}</strong>
            <ArrowRightOutlined />
          </Link>
        ))}
        <Tooltip title="刷新概览">
          <Button
            type="text"
            icon={<ReloadOutlined />}
            aria-label="刷新概览"
            loading={query.isFetching}
            onClick={() => void query.refetch()}
          />
        </Tooltip>
      </section>
      <div className="home-sample">
        <span>
          {snapshot ? '更新于 ' + formatTime(snapshot.sampled_at_ms) : '正在读取本地数据'}
        </span>
        {connected && metrics.running > 0 && (
          <span>
            {metrics.running} 条下载中 · {formatBytes(Math.round(metrics.speed))}/s
          </span>
        )}
      </div>
      <section className="home-shortcuts" aria-label="快捷操作">
        <Button type="primary" icon={<LinkOutlined />} onClick={() => void navigate('/parse')}>
          解析链接
        </Button>
        <Button icon={<SearchOutlined />} onClick={() => void navigate('/search')}>
          搜索笔记
        </Button>
        <Button icon={<UserOutlined />} onClick={() => void navigate('/users')}>
          打开用户空间
        </Button>
        <Link to="/accounts" className="home-account">
          {accounts.isError
            ? '账号读取失败'
            : defaultAccount
              ? defaultAccount.nickname || defaultAccount.name
              : '配置访问账号'}
          <ArrowRightOutlined />
        </Link>
      </section>
      {!accounts.isPending && !usable && (
        <Alert
          className="workspace-alert"
          type="info"
          title="暂无可用访问账号"
          action={<Button onClick={() => void navigate('/accounts')}>管理账号</Button>}
        />
      )}
      {query.isError && (
        <Alert
          className="workspace-alert"
          type="warning"
          title={snapshot ? '刷新失败，保留上次概览' : '概览加载失败'}
          description={query.error.message}
          action={<Button onClick={() => void query.refetch()}>重试</Button>}
        />
      )}
      <div className="home-work-grid">
        <section className="home-recent" aria-label="最近笔记">
          <div className="home-section-heading">
            <h2>最近笔记</h2>
            <Link to="/notes">
              笔记库 <ArrowRightOutlined />
            </Link>
          </div>
          {query.isPending ? (
            <Skeleton active paragraph={{ rows: 5 }} />
          ) : snapshot?.recent_notes?.length ? (
            <div className="home-note-grid">
              {snapshot.recent_notes.map((note) => (
                <article key={note.id}>
                  <Link
                    to={'/notes/' + note.id}
                    className="home-note-cover"
                    aria-label={'查看笔记：' + (note.title || note.id)}
                  >
                    <NoteCover src={note.cover_url} title={note.title} />
                  </Link>
                  <Link to={'/notes/' + note.id} className="home-note-title">
                    {note.title || '无标题笔记'}
                  </Link>
                  <AuthorLink
                    userID={note.author_id}
                    name={note.author_name}
                    avatarURL={note.author_avatar}
                    accountID={note.account_id}
                  />
                </article>
              ))}
            </div>
          ) : (
            !query.isError && <div className="home-empty">暂无保存的笔记</div>
          )}
        </section>
        <section aria-label="当前任务">
          <div className="home-section-heading">
            <h2>当前任务</h2>
            <Link to="/downloads?group=pending">
              任务队列 <ArrowRightOutlined />
            </Link>
          </div>
          {query.isPending ? (
            <Skeleton active paragraph={{ rows: 5 }} />
          ) : snapshot?.task_highlights?.length ? (
            <div className="home-task-list">
              {snapshot.task_highlights.map((item) => (
                <div className="home-task" key={item.kind + ':' + item.id}>
                  <Link to={target(item)}>
                    <span>{item.title || '无标题任务'}</span>
                    <small>{highlightState(item) || '待处理'}</small>
                    <ArrowRightOutlined />
                  </Link>
                  <div className="home-task-outcome">
                    {item.item_count > 0 ? (
                      <span>
                        {item.completed_count} / {item.item_count}{' '}
                        {item.kind === HighlightKind.Download ? '个文件' : '条笔记'}
                      </span>
                    ) : (
                      <span>正在发现笔记</span>
                    )}
                    {item.failed_count > 0 && (
                      <span className="home-task-error">{item.failed_count} 项未完成</span>
                    )}
                  </div>
                  {item.author_id && (
                    <AuthorLink
                      userID={item.author_id}
                      name={item.author_name}
                      accountID={item.account_id}
                    />
                  )}
                </div>
              ))}
            </div>
          ) : (
            !query.isError && <div className="home-empty">暂无进行中或待处理任务</div>
          )}
        </section>
      </div>
      <section className="home-completed" aria-label="最近完成">
        <div className="home-section-heading">
          <h2>最近完成</h2>
          <Link to="/downloads?group=finished">
            已完成任务 <ArrowRightOutlined />
          </Link>
        </div>
        {query.isPending ? (
          <Skeleton active />
        ) : snapshot?.recent_completed?.length ? (
          <div className="home-completed-list">
            {snapshot.recent_completed.map((item) => (
              <div className="home-completed-row" key={item.id}>
                <DownloadOutlined />
                <Link to={'/downloads?group=finished&task=' + item.id}>
                  {item.title || '无标题笔记'}
                </Link>
                <AuthorLink
                  userID={item.author_id}
                  name={item.author_name}
                  accountID={item.account_id}
                />
                <time>{formatTime(item.updated_at_ms)}</time>
                <Tooltip title="打开文件夹">
                  <Button
                    type="text"
                    icon={<FolderOpenOutlined />}
                    aria-label={'打开目录：' + item.title}
                    loading={open.isPending && open.variables === item.id}
                    onClick={() => open.mutate(item.id)}
                  />
                </Tooltip>
              </div>
            ))}
          </div>
        ) : (
          !query.isError && <div className="home-empty">暂无完成记录</div>
        )}
      </section>
      <div className="home-footer">
        <Link to="/settings?section=cache">
          缓存与运行指标 <ArrowRightOutlined />
        </Link>
        <Link to="/settings">偏好设置</Link>
      </div>
    </div>
  );
}

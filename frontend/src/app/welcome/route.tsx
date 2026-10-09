import { lazy, Suspense, useEffect, useState } from 'react';
import { Alert, Button, Card, Empty, List, Progress, Skeleton, Space, Statistic, Tag } from 'antd';
import { SafeTooltip as Tooltip } from '@/shared/components/SafeTooltip';
import {
  ArrowRightOutlined,
  DownloadOutlined,
  LinkOutlined,
  ReloadOutlined,
  SearchOutlined,
  UserOutlined,
  FileTextOutlined,
  WarningOutlined,
  CheckCircleOutlined,
  DatabaseOutlined,
} from '@ant-design/icons';
import { Link, useNavigate } from 'react-router';
import { useQuery } from '@tanstack/react-query';
import { getWorkspaceSnapshot } from '@/shared/bridge';
import {
  AccountStatus,
  DownloadState,
  HighlightKind,
  type WorkspaceHighlight,
} from '@/shared/contracts';
import { listAccounts } from '@/features/accounts/api';
import { states } from '@/features/downloads/labels';
import { collectionStates } from '@/features/parsing/labels';
import { parseStates, formatTime, formatBytes } from '@/features/notes/labels';
import { useDownloadMetrics, useDownloadConnection } from '@/features/downloads/progress-store';
const Charts = lazy(() => import('./WorkspaceCharts'));

function localDay() {
  const start = new Date();
  start.setHours(0, 0, 0, 0);
  const day_boundaries = Array.from({ length: 8 }, (_, i) => {
    const date = new Date(start);
    date.setDate(date.getDate() + i - 6);
    return date.getTime();
  });
  return { day_start_ms: day_boundaries[6], day_end_ms: day_boundaries[7], day_boundaries };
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
function label(item: WorkspaceHighlight) {
  return item.kind === HighlightKind.Download
    ? states[item.download_state]?.label
    : item.kind === HighlightKind.ParseGroup
      ? collectionStates[item.collection_state]?.label
      : parseStates[item.parse_state]?.label;
}
export function Component() {
  const navigate = useNavigate();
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
  const account = accounts.data?.find((a) => a.is_default);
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
  const snapshot = query.data;
  const metrics = useDownloadMetrics();
  const connected = useDownloadConnection() && metrics.fresh && !metrics.limited;
  const cards = [
    {
      label: '本地笔记',
      value: snapshot?.counts.note_total,
      to: '/notes',
      icon: <FileTextOutlined />,
      color: 'blue',
    },
    {
      label: '下载中',
      value: snapshot?.counts.download_active,
      to: '/downloads?group=ongoing',
      icon: <DownloadOutlined />,
      color: 'cyan',
    },
    {
      label: '需处理下载',
      value: snapshot?.counts.download_attention,
      to: '/downloads?group=attention',
      icon: <WarningOutlined />,
      color: 'amber',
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
      icon: <CheckCircleOutlined />,
      color: 'green',
    },
  ];
  const total = snapshot?.composition?.all || 0;
  const composition = [
    { name: '图文', count: snapshot?.composition?.images || 0, kind: 'image', color: '#2b9d88' },
    { name: '视频', count: snapshot?.composition?.videos || 0, kind: 'video', color: '#5274d8' },
    {
      name: '其他',
      count: total - (snapshot?.composition?.images || 0) - (snapshot?.composition?.videos || 0),
      kind: '',
      color: '#9b8cba',
    },
  ];
  return (
    <div className="page workspace-page home-page dashboard-page" aria-label="工作空间概览">
      <div className="dashboard-toolbar">
        <Space wrap>
          <Button type="primary" icon={<LinkOutlined />} onClick={() => void navigate('/parse')}>
            解析链接
          </Button>
          <Button icon={<SearchOutlined />} onClick={() => void navigate('/search')}>
            搜索笔记
          </Button>
          <Button icon={<UserOutlined />} onClick={() => void navigate('/users')}>
            打开用户空间
          </Button>
        </Space>
        <Space>
          <Link to="/accounts">{account?.nickname || account?.name || '管理账号'}</Link>
          <Tooltip title="刷新概览">
            <Button
              type="text"
              icon={<ReloadOutlined />}
              aria-label="刷新概览"
              loading={query.isFetching}
              onClick={() => void query.refetch()}
            />
          </Tooltip>
        </Space>
      </div>
      {!accounts.isPending && !usable && (
        <Alert
          type="info"
          title="暂无可用访问账号"
          action={<Button onClick={() => void navigate('/accounts')}>管理账号</Button>}
        />
      )}
      {query.isError && (
        <Alert
          type="warning"
          title={snapshot ? '刷新失败，保留上次概览' : '概览加载失败'}
          description={query.error.message}
          action={<Button onClick={() => void query.refetch()}>重试</Button>}
        />
      )}
      <section className="dashboard-metrics" aria-label="业务指标">
        {cards.map((item) => (
          <Link key={item.label} to={item.to} className="dashboard-metric">
            <Card size="small">
              <div className="metric-topline">
                <span className={'metric-icon metric-' + item.color}>{item.icon}</span>
                <ArrowRightOutlined />
              </div>
              <Statistic title={item.label} value={item.value ?? '—'} />
            </Card>
          </Link>
        ))}
      </section>
      <Suspense
        fallback={
          <div className="dashboard-chart-grid">
            <Skeleton active />
            <Skeleton active />
          </div>
        }
      >
        <Charts
          history={metrics.history}
          historyAtMS={metrics.historyAtMS}
          sampledAtMS={metrics.sampledAtMS}
          connected={connected}
          trend={snapshot?.trend || []}
          running={metrics.running}
          queued={metrics.queued}
          speed={metrics.speed}
        />
      </Suspense>
      <div className="dashboard-bottom-grid">
        <section className="dashboard-composition" aria-label="笔记构成">
          <div className="home-section-heading">
            <h2>笔记构成</h2>
            <Link to="/notes">
              笔记库 <ArrowRightOutlined />
            </Link>
          </div>
          {composition.map((item) => (
            <Link
              key={item.name}
              to={'/notes' + (item.kind ? '?kind=' + item.kind : '')}
              className="composition-row"
            >
              <span>{item.name}</span>
              <Progress
                percent={total ? Math.round((item.count / total) * 100) : 0}
                showInfo={false}
                strokeColor={item.color}
              />
              <strong>{item.count}</strong>
            </Link>
          ))}
          <div className="dashboard-cache-summary">
            <span>
              <Tag>LivePhoto</Tag>
              {snapshot?.composition?.live || 0} 条
            </span>
            <Link to="/settings?section=cache">
              <DatabaseOutlined /> 本地封面 {snapshot?.covers?.count || 0} 张 ·{' '}
              {formatBytes(snapshot?.covers?.bytes || 0)}
            </Link>
          </div>
        </section>
        <section aria-label="当前任务">
          <div className="home-section-heading">
            <h2>当前任务</h2>
            <Link to="/downloads?group=ongoing">
              任务队列 <ArrowRightOutlined />
            </Link>
          </div>
          {query.isPending ? (
            <Skeleton active />
          ) : (
            <List
              size="small"
              className="dashboard-task-list"
              dataSource={snapshot?.task_highlights || []}
              locale={{
                emptyText: (
                  <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无待处理任务" />
                ),
              }}
              renderItem={(item) => (
                <List.Item>
                  <Link to={target(item)} className="dashboard-task">
                    <div>
                      <strong>{item.title || '解析作业'}</strong>
                      <span>{label(item)}</span>
                    </div>
                    <Progress
                      size="small"
                      percent={
                        item.item_count
                          ? Math.round((item.completed_count / item.item_count) * 100)
                          : 0
                      }
                      status={item.failed_count ? 'exception' : 'normal'}
                      showInfo={false}
                    />
                    <small>
                      {item.completed_count} / {item.item_count}
                      {item.failed_count ? ' · ' + item.failed_count + ' 项失败' : ''}
                    </small>
                  </Link>
                </List.Item>
              )}
            />
          )}
        </section>
      </div>
      <div className="dashboard-sample">
        {snapshot ? '更新于 ' + formatTime(snapshot.sampled_at_ms) : '正在读取本地数据'}
        <Link to="/downloads?group=finished">
          已完成任务 <ArrowRightOutlined />
        </Link>
      </div>
    </div>
  );
}

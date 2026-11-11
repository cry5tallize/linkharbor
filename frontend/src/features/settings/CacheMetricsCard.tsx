import { memo, useEffect, useRef, useSyncExternalStore } from 'react';
import { Alert, Button, Card, Collapse, Progress, Skeleton } from 'antd';
import { SafeTooltip as Tooltip } from '@/shared/components/SafeTooltip';
import { CloudOutlined, DatabaseOutlined, ReloadOutlined } from '@ant-design/icons';
import { useSearchParams } from 'react-router';
import { localCacheMetrics } from '@/shared/cache-observability';
import { formatTime } from '@/features/notes/labels';
import type { CacheSnapshot } from '@/shared/contracts';
import { intervalRequests, intervalHitRate } from './monitoring-metrics';
import { hitRate, occupancy } from './cache-metrics';
import { CoverCacheSettings } from './CoverCacheSettings';

export const CacheMetricsCard = memo(function CacheMetricsCard({
  data,
  previous,
  intervalMS,
  pending,
  error,
  fetching,
  refresh,
}: {
  data?: CacheSnapshot;
  previous?: CacheSnapshot;
  intervalMS: number;
  pending: boolean;
  error: Error | null;
  fetching: boolean;
  refresh: () => void;
}) {
  const [params] = useSearchParams();
  const ref = useRef<HTMLDivElement>(null);
  const local = useSyncExternalStore(localCacheMetrics.subscribe, localCacheMetrics.snapshot);
  useEffect(() => {
    if (params.get('section') !== 'cache') return;
    const frame = requestAnimationFrame(() => ref.current?.scrollIntoView?.({ block: 'start' }));
    return () => cancelAnimationFrame(frame);
  }, [params]);
  const rows = data
    ? [
        {
          name: '搜索会话',
          capacity: data.search.session_capacity,
          stats: data.search.sessions,
          algorithm: data.search.algorithm,
          ttl: data.search.ttl_ms,
        },
        {
          name: '搜索页面',
          capacity: data.search.page_capacity,
          stats: data.search.pages,
          algorithm: data.search.algorithm,
          ttl: data.search.ttl_ms,
        },
        {
          name: '用户资料',
          capacity: data.users.profile_capacity,
          stats: data.users.profiles,
          algorithm: data.users.algorithm,
          ttl: data.users.ttl_ms,
        },
        {
          name: '用户列表会话',
          capacity: data.users.session_capacity,
          stats: data.users.sessions,
          algorithm: data.users.algorithm,
          ttl: data.users.ttl_ms,
        },
        {
          name: '用户列表页面',
          capacity: data.users.page_capacity,
          stats: data.users.pages,
          algorithm: data.users.algorithm,
          ttl: data.users.ttl_ms,
        },
      ]
    : [];
  const requests = data
    ? [
        {
          kind: 'search',
          requests: data.search.remote_requests,
          failures: data.search.remote_failures,
          completed: data.search.remote_completed,
          average_ms: data.search.remote_average_ms,
        },
        ...(data.users.requests || []),
      ]
    : [];
  const names: Record<string, string> = {
    search: '搜索笔记',
    profile: '用户资料',
    posted: '发布笔记',
    collected: '收藏笔记',
  };
  const intervals = data && previous ? intervalRequests(data, previous, intervalMS) : [];
  const samePolicy = rows.every(
    (r) => r.algorithm === rows[0]?.algorithm && r.ttl === rows[0]?.ttl,
  );
  return (
    <div ref={ref} className="settings-cache-slot" id="cache-metrics">
      <Card
        className="settings-card cache-overview-card"
        title={
          <span className="settings-card-title">
            <Tooltip
              title="这里看搜索页和用户列表页的缓存命中、占用与淘汰情况。"
              trigger={['hover', 'focus', 'click']}
            >
              <button type="button" className="monitoring-help" aria-label="说明：缓存指标">
                <DatabaseOutlined aria-hidden="true" />
              </button>
            </Tooltip>
            缓存指标
          </span>
        }
        extra={
          <Tooltip title="刷新缓存指标">
            <Button
              type="text"
              icon={<ReloadOutlined />}
              aria-label="刷新缓存指标"
              loading={fetching}
              onClick={refresh}
            />
          </Tooltip>
        }
      >
        <CoverCacheSettings />
        <div className="cache-card-meta">
          <span>
            启动后累计
            {data && samePolicy
              ? ' · ' + rows[0].algorithm + ' · 固定 ' + Math.round(rows[0].ttl / 60000) + ' 分钟'
              : ''}
          </span>
          <span>{data ? '采样于 ' + formatTime(data.sampled_at_ms) : '等待采样'}</span>
        </div>
        {error && (
          <Alert
            className="workspace-alert"
            type="warning"
            title={data ? '刷新失败，保留上次采样' : '缓存指标加载失败'}
            description={error.message}
            action={<Button onClick={refresh}>重试</Button>}
          />
        )}
        {pending ? (
          <Skeleton active paragraph={{ rows: 5 }} />
        ) : (
          data && (
            <>
              <div className="cache-key-metrics">
                <div>
                  <span>搜索页命中率</span>
                  <strong>{hitRate(data.search.pages)}</strong>
                  <small>
                    命中 {data.search.pages.hits} / 读取{' '}
                    {data.search.pages.hits + data.search.pages.misses}
                  </small>
                  <small>
                    本区间 {intervalHitRate(data.search.pages, previous?.search.pages, intervalMS)}
                  </small>
                </div>
                <div>
                  <span>用户列表页命中率</span>
                  <strong>{hitRate(data.users.pages)}</strong>
                  <small>
                    命中 {data.users.pages.hits} / 读取{' '}
                    {data.users.pages.hits + data.users.pages.misses}
                  </small>
                  <small>
                    本区间 {intervalHitRate(data.users.pages, previous?.users.pages, intervalMS)}
                  </small>
                </div>
                <div>
                  <span>本窗口本地切页</span>
                  <strong>
                    {local.search + local.posted + local.collected}
                    <small> 次</small>
                  </strong>
                  <small>
                    搜索 {local.search} · 发布 {local.posted} · 收藏 {local.collected}
                  </small>
                </div>
              </div>
              <div className="cache-capacity-heading">
                <h3>缓存容量</h3>
                <span>占用 / 上限</span>
              </div>
              <div className="cache-capacity-list">
                {rows.map((row) => (
                  <div className="cache-capacity-row" key={row.name}>
                    <div>
                      <strong>{row.name}</strong>
                      {!samePolicy && (
                        <small>
                          {row.algorithm} · {Math.round(row.ttl / 60000)} 分钟
                        </small>
                      )}
                    </div>
                    <Progress
                      percent={occupancy(row.stats.size, row.capacity)}
                      showInfo={false}
                      size="small"
                      strokeColor="var(--ws-primary)"
                    />
                    <span>
                      {row.stats.size} / {row.capacity}
                    </span>
                  </div>
                ))}
              </div>
              <Collapse
                ghost
                size="small"
                className="cache-diagnostics"
                items={[
                  {
                    key: 'details',
                    label: '详细统计',
                    children: (
                      <>
                        <div className="cache-detail-grid">
                          {rows.map((row) => (
                            <div key={row.name}>
                              <strong>{row.name}</strong>
                              <span>命中率 {hitRate(row.stats)}</span>
                              <span>
                                命中 {row.stats.hits} · 未命中 {row.stats.misses}
                              </span>
                              <span>原生淘汰 {row.stats.evictions}</span>
                            </div>
                          ))}
                        </div>
                        <div className="cache-reason-grid">
                          {[
                            { name: '搜索会话', stats: data.search },
                            { name: '用户资料与会话', stats: data.users },
                          ].map(({ name, stats }) => (
                            <div key={name}>
                              <strong>{name}</strong>
                              <span>容量淘汰 {stats.capacity_evictions} 次</span>
                              <span>到期 {stats.expirations} 次</span>
                              <span>主动失效 {stats.invalidations} 次</span>
                            </div>
                          ))}
                        </div>
                      </>
                    ),
                  },
                ]}
              />
            </>
          )
        )}
      </Card>
      <Card
        className="settings-card cache-requests-card"
        title={
          <span className="settings-card-title">
            <Tooltip
              title="搜索和用户相关接口发出的远端请求统计，不包含应用里所有网络请求。"
              trigger={['hover', 'focus', 'click']}
            >
              <button type="button" className="monitoring-help" aria-label="说明：远端请求">
                <CloudOutlined aria-hidden="true" />
              </button>
            </Tooltip>
            远端请求
          </span>
        }
      >
        <p className="workspace-muted">搜索与用户相关接口 · 启动后累计；区间为最近一次有效采样。</p>
        {pending ? (
          <Skeleton active paragraph={{ rows: 3 }} />
        ) : data ? (
          <div className="cache-request-list">
            <div className="cache-request-head">
              <span>类别</span>
              <span>请求</span>
              <span>失败</span>
              <span>平均耗时</span>
            </div>
            {requests.map((row) => (
              <div className="cache-request-row" key={row.kind}>
                <strong>{names[row.kind] || row.kind}</strong>
                <span>{row.requests}</span>
                <span className={row.failures ? 'cache-request-failure' : ''}>
                  {row.failures}
                  {row.completed > 0 && row.failures > 0 && (
                    <small>{((row.failures / row.completed) * 100).toFixed(1)}%</small>
                  )}
                </span>
                <span>
                  {row.completed > 0
                    ? row.average_ms >= 1000
                      ? (row.average_ms / 1000).toFixed(2) + ' s'
                      : row.average_ms + ' ms'
                    : row.requests
                      ? '等待完成'
                      : '暂无请求'}
                </span>
              </div>
            ))}
            <div className="monitoring-table-wrap">
              <table className="monitoring-table">
                <caption>最近采样区间</caption>
                <thead>
                  <tr>
                    <th scope="col">类别</th>
                    <th scope="col">请求速率</th>
                    <th scope="col">失败率</th>
                    <th scope="col">平均耗时</th>
                  </tr>
                </thead>
                <tbody>
                  {intervals.map((row) => (
                    <tr key={row.kind}>
                      <th scope="row">{names[row.kind] || row.kind}</th>
                      <td>{row.rate === null ? '—' : row.rate.toFixed(2) + ' 次/s'}</td>
                      <td>{row.failureRate === null ? '—' : row.failureRate.toFixed(1) + '%'}</td>
                      <td>{row.averageMS === null ? '—' : row.averageMS.toFixed(1) + ' ms'}</td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>
          </div>
        ) : (
          <div className="workspace-muted">暂无可用采样</div>
        )}
      </Card>
    </div>
  );
});

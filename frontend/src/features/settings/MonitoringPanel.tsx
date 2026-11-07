import { lazy, Suspense, useEffect, useState } from 'react';
import {
  Alert,
  Button,
  Card,
  Collapse,
  Descriptions,
  Empty,
  Select,
  Skeleton,
  Space,
  Switch,
  Tag,
} from 'antd';
import { ReloadOutlined } from '@ant-design/icons';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import type { CacheSnapshot, MonitoringView } from '@/shared/contracts';
import { formatBytes } from '@/features/notes/labels';
import { getMonitoringView } from './api';
import { CacheMetricsCard } from './CacheMetricsCard';
import { mergeMonitoringView, milliseconds } from './monitoring-metrics';

const MonitoringCharts = lazy(() => import('./MonitoringCharts'));
const number = (value: number) => value.toLocaleString('zh-CN', { maximumFractionDigits: 2 });

export function MonitoringPanel() {
  const [minutes, setMinutes] = useState(15);
  const [automatic, setAutomatic] = useState(true);
  const [visible, setVisible] = useState(() => document.visibilityState !== 'hidden');
  const [now, setNow] = useState(() => Date.now());
  const client = useQueryClient();
  useEffect(() => {
    const changed = () => setVisible(document.visibilityState !== 'hidden');
    document.addEventListener('visibilitychange', changed);
    return () => document.removeEventListener('visibilitychange', changed);
  }, []);
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 5000);
    return () => window.clearInterval(timer);
  }, []);
  const queryKey = ['monitoring', minutes] as const;
  const query = useQuery({
    queryKey,
    queryFn: async ({ signal }) => {
      const previous = client.getQueryData<MonitoringView>(queryKey);
      const next = await getMonitoringView(
        {
          range_minutes: minutes,
          after_sequence: previous?.latest.sequence || 0,
          instance_id: previous?.instance_id || '',
        },
        signal,
      );
      return mergeMonitoringView(previous, next, minutes);
    },
    enabled: visible,
    refetchInterval: automatic && visible ? 5000 : false,
    refetchOnWindowFocus: automatic,
    staleTime: 0,
    retry: false,
  });
  const view = query.data;
  const latest = view?.latest;
  const p = latest?.runtime;
  const interval = latest?.interval;
  const refresh = () => {
    void query.refetch();
  };
  const snapshot =
    latest && !latest.business_error
      ? ({
          sampled_at_ms: latest.sampled_at_ms,
          search: latest.business.search,
          users: latest.business.users,
        } satisfies CacheSnapshot)
      : undefined;
  const previous =
    view?.previous && !view.previous.business_error
      ? ({
          sampled_at_ms: view.previous.sampled_at_ms,
          search: view.previous.business.search,
          users: view.previous.business.users,
        } satisfies CacheSnapshot)
      : undefined;
  const ageMS = latest ? now - latest.sampled_at_ms : 0;
  return (
    <div className="monitoring-panel">
      <div className="monitoring-toolbar">
        <div>
          <strong>应用运行监控</strong>
          <p>后端每 5 秒采集 · 内存保留最近 24 小时 · 重启后清空</p>
        </div>
        <Space wrap>
          <Select
            aria-label="监控时间范围"
            value={minutes}
            onChange={setMinutes}
            options={[
              { value: 15, label: '最近 15 分钟' },
              { value: 60, label: '最近 1 小时' },
              { value: 120, label: '最近 2 小时' },
              { value: 360, label: '最近 6 小时' },
              { value: 1440, label: '最近 24 小时' },
            ]}
          />
          <label className="monitoring-auto">
            <Switch
              size="small"
              checked={automatic}
              onChange={setAutomatic}
              aria-label="自动刷新指标"
            />
            自动刷新
          </label>
          <Button icon={<ReloadOutlined />} onClick={refresh} loading={query.isFetching}>
            刷新指标
          </Button>
        </Space>
      </div>
      <div className="monitoring-sample-meta" aria-live="polite">
        <span>
          {latest
            ? '采样于 ' + new Date(latest.sampled_at_ms).toLocaleTimeString('zh-CN')
            : '等待首次采样'}
        </span>
        <span>{view ? '历史粒度 ' + view.resolution_ms / 1000 + ' 秒' : ''}</span>
        {ageMS > 15000 && <Tag color="warning">采样已过期</Tag>}
      </div>
      {query.isError && (
        <Alert
          type="warning"
          title={view ? '刷新失败，保留上次采样' : '运行指标读取失败'}
          description={query.error.message}
          action={<Button onClick={refresh}>重试</Button>}
        />
      )}
      {latest?.business_error && (
        <Alert
          type="warning"
          title="业务指标读取失败，运行指标仍可用"
          description={latest.business_error}
        />
      )}
      {!!view?.unsupported?.length && (
        <Alert
          type="info"
          title="部分运行时指标不可用"
          description="当前 Go 版本不支持部分采集项，请在运行详情查看名称；对应数值不应视为有效的零值。"
        />
      )}
      {query.isPending ? (
        <Skeleton active paragraph={{ rows: 7 }} />
      ) : p && interval && latest && view ? (
        <>
          <Card
            className="settings-card"
            title="运行概览"
            extra={<span className="workspace-muted">仅 Go 后端，不含 WebView</span>}
          >
            <dl className="monitoring-overview">
              <div>
                <dt>当前堆对象占用</dt>
                <dd>{formatBytes(p.heap_bytes)}</dd>
              </div>
              <div>
                <dt>区间分配速率</dt>
                <dd>
                  {interval.valid
                    ? formatBytes(interval.allocated_bytes / (interval.duration_ms / 1000)) + '/s'
                    : '—'}
                </dd>
              </div>
              <div>
                <dt>GC 总次数 / 区间新增</dt>
                <dd>
                  {number(p.gc_total)} / {interval.valid ? number(interval.gc_cycles) : '—'}
                </dd>
              </div>
              <div>
                <dt>区间 GC 暂停 P95</dt>
                <dd>{milliseconds(interval.gc_pause_p95_ms)}</dd>
              </div>
              <div>
                <dt>Goroutine</dt>
                <dd>{number(p.goroutines)}</dd>
              </div>
            </dl>
            <p className="monitoring-footnote">
              区间指标基于相邻有效采样；无暂停样本显示 —。延迟分位数为直方图桶上界估算，不是完整 GC
              周期耗时。
            </p>
          </Card>
          <Suspense fallback={<Skeleton active paragraph={{ rows: 6 }} />}>
            <MonitoringCharts points={view.history || []} resolutionMS={view.resolution_ms} />
          </Suspense>
          <Collapse
            className="monitoring-details"
            items={[
              {
                key: 'runtime',
                label: '运行详情 · 内存、GC、调度与数据库',
                children: (
                  <>
                    <Descriptions
                      title="内存与分配"
                      column={{ xs: 1, sm: 2, lg: 3 }}
                      size="small"
                      items={[
                        {
                          key: 'mapped',
                          label: 'Go 映射内存',
                          children: formatBytes(p.mapped_bytes),
                        },
                        {
                          key: 'free',
                          label: '堆空闲 / 未用空间',
                          children:
                            formatBytes(p.heap_free_bytes) +
                            ' / ' +
                            formatBytes(p.heap_unused_bytes),
                        },
                        {
                          key: 'released',
                          label: '堆已归还系统',
                          children: formatBytes(p.heap_released_bytes),
                        },
                        { key: 'stack', label: '栈内存', children: formatBytes(p.stack_bytes) },
                        {
                          key: 'metadata',
                          label: '运行时元数据',
                          children: formatBytes(p.metadata_bytes),
                        },
                        { key: 'objects', label: '当前堆对象数', children: number(p.heap_objects) },
                        {
                          key: 'allocated',
                          label: '累计分配 / 释放',
                          children:
                            formatBytes(p.allocated_bytes) + ' / ' + formatBytes(p.freed_bytes),
                        },
                        {
                          key: 'object-total',
                          label: '累计分配 / 释放对象',
                          children: number(p.allocated_objects) + ' / ' + number(p.freed_objects),
                        },
                      ]}
                    />
                    <Descriptions
                      title="垃圾回收"
                      column={{ xs: 1, sm: 2, lg: 3 }}
                      size="small"
                      items={[
                        {
                          key: 'cycles',
                          label: '自动 / 强制 GC',
                          children: number(p.gc_automatic) + ' / ' + number(p.gc_forced),
                        },
                        {
                          key: 'goal',
                          label: 'GC 堆目标',
                          children: formatBytes(p.heap_goal_bytes),
                        },
                        {
                          key: 'gogc',
                          label: 'GOGC',
                          children: p.gogc === 18446744073709552000 ? '关闭' : number(p.gogc) + '%',
                        },
                        {
                          key: 'limit',
                          label: 'Go 内存软上限',
                          children:
                            p.memory_limit_bytes === null
                              ? '未设置'
                              : formatBytes(p.memory_limit_bytes),
                        },
                        {
                          key: 'percentiles',
                          label: '暂停 P50 / P95 / P99',
                          children: [
                            interval.gc_pause_p50_ms,
                            interval.gc_pause_p95_ms,
                            interval.gc_pause_p99_ms,
                          ]
                            .map(milliseconds)
                            .join(' / '),
                        },
                        {
                          key: 'samples',
                          label: '区间暂停样本数',
                          children: number(interval.gc_pause_samples),
                        },
                        {
                          key: 'cpu',
                          label: '累计 GC / Assist CPU',
                          children:
                            number(p.gc_cpu_seconds) +
                            ' / ' +
                            number(p.gc_assist_seconds) +
                            ' CPU-s',
                        },
                        {
                          key: 'cpu-share',
                          label: '区间 GC CPU 占比',
                          children:
                            interval.valid && interval.cpu_seconds > 0
                              ? number((interval.gc_cpu_seconds / interval.cpu_seconds) * 100) + '%'
                              : '—',
                        },
                      ]}
                    />
                    <Descriptions
                      title="调度与运行状态"
                      column={{ xs: 1, sm: 2, lg: 3 }}
                      size="small"
                      items={[
                        {
                          key: 'uptime',
                          label: '监控运行时长',
                          children: number(latest.elapsed_ms / 60000) + ' 分钟',
                        },
                        { key: 'go', label: 'Go 版本', children: view.go_version },
                        { key: 'procs', label: 'GOMAXPROCS', children: number(p.gomaxprocs) },
                        {
                          key: 'sched',
                          label: '区间调度等待 P95 / P99',
                          children:
                            milliseconds(interval.scheduler_p95_ms) +
                            ' / ' +
                            milliseconds(interval.scheduler_p99_ms),
                        },
                        {
                          key: 'mutex',
                          label: '累计锁等待',
                          children: number(p.mutex_wait_seconds) + ' s',
                        },
                        {
                          key: 'mutex-delta',
                          label: '区间锁等待增量',
                          children: interval.valid
                            ? milliseconds(interval.mutex_wait_seconds * 1000)
                            : '—',
                        },
                      ]}
                    />
                    {!latest.business_error && (
                      <div className="monitoring-table-wrap">
                        <table className="monitoring-table">
                          <caption>数据库连接池 · 累计等待并非 SQL 执行耗时</caption>
                          <thead>
                            <tr>
                              {[
                                '连接池',
                                '打开 / 上限',
                                '使用中',
                                '空闲',
                                '等待次数',
                                '累计等待',
                              ].map((name) => (
                                <th key={name} scope="col">
                                  {name}
                                </th>
                              ))}
                            </tr>
                          </thead>
                          <tbody>
                            {(['reader', 'writer'] as const).map((key) => {
                              const pool = latest.business.database[key];
                              return (
                                <tr key={key}>
                                  <th scope="row">{key === 'reader' ? '读取' : '写入'}</th>
                                  <td>
                                    {pool.OpenConnections} / {pool.MaxOpenConnections}
                                  </td>
                                  <td>{pool.InUse}</td>
                                  <td>{pool.Idle}</td>
                                  <td>{pool.WaitCount}</td>
                                  <td>{milliseconds(pool.WaitDuration / 1e6)}</td>
                                </tr>
                              );
                            })}
                          </tbody>
                        </table>
                      </div>
                    )}
                    <Descriptions
                      title="采集器"
                      column={{ xs: 1, sm: 2, lg: 3 }}
                      size="small"
                      items={[
                        {
                          key: 'cost',
                          label: '本次采集耗时',
                          children: milliseconds(latest.collection_ms),
                        },
                        {
                          key: 'missed',
                          label: '漏采次数',
                          children: number(latest.missed_samples),
                        },
                        {
                          key: 'points',
                          label: '明细 / 分钟历史点数',
                          children: view.raw_points + ' / ' + view.minute_points,
                        },
                        {
                          key: 'retention',
                          label: '保留策略',
                          children: '5 秒 × 2 小时；1 分钟 × 24 小时',
                        },
                        {
                          key: 'unsupported',
                          label: '不支持的指标',
                          children: view.unsupported?.length ? view.unsupported.join('、') : '无',
                        },
                      ]}
                    />
                    <p className="monitoring-footnote">
                      Go 映射内存不是进程工作集。CPU 指标为 Go 运行时估算，只与同类运行时 CPU
                      指标比较。累计锁等待可能超过墙上时间。
                    </p>
                  </>
                ),
              },
            ]}
          />
        </>
      ) : (
        !query.isError && <Empty description="尚无运行采样" />
      )}
      <CacheMetricsCard
        data={snapshot}
        previous={previous}
        intervalMS={interval?.valid ? interval.duration_ms : 0}
        pending={query.isPending}
        error={query.error || (latest?.business_error ? new Error(latest.business_error) : null)}
        fetching={query.isFetching}
        refresh={refresh}
      />
    </div>
  );
}

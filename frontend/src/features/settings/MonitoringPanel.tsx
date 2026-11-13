import { lazy, Suspense, useEffect, useState } from 'react';
import { Alert, Button, Card, Empty, Select, Skeleton, Space, Switch, Tag } from 'antd';
import { ReloadOutlined } from '@ant-design/icons';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import type { CacheSnapshot, MonitoringView } from '@/shared/contracts';
import { formatBytes } from '@/features/notes/labels';
import { getMonitoringView } from './api';
import { CacheMetricsCard } from './CacheMetricsCard';
import { MetricHelp } from './MetricHelp';
import { RuntimeDetails } from './RuntimeDetails';
import { ThumbnailDiagnosticsCard } from './ThumbnailDiagnosticsCard';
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
                <dt>
                  <MetricHelp
                    label="当前堆对象占用"
                    explanation="现在 Go 后端堆里的对象占用多少空间；不等于整个应用进程占用，也不包括 WebView。"
                  />
                </dt>
                <dd>{formatBytes(p.heap_bytes)}</dd>
              </div>
              <div>
                <dt>
                  <MetricHelp
                    label="区间分配速率"
                    explanation="最近两次有效采样之间，Go 平均每秒新分配多少内存；即使分配很多，GC 也可能同时回收，所以不是内存每秒净增长。"
                  />
                </dt>
                <dd>
                  {interval.valid
                    ? formatBytes(interval.allocated_bytes / (interval.duration_ms / 1000)) + '/s'
                    : '—'}
                </dd>
              </div>
              <div>
                <dt>
                  <MetricHelp
                    label="GC 总次数 / 区间新增"
                    explanation="本次启动以来 GC 总共运行多少轮 / 最近有效采样区间又运行多少轮；不是暂停次数，也不是回收耗时。"
                  />
                </dt>
                <dd>
                  {number(p.gc_total)} / {interval.valid ? number(interval.gc_cycles) : '—'}
                </dd>
              </div>
              <div>
                <dt>
                  <MetricHelp
                    label="区间 GC 暂停 P95"
                    explanation="最近有效采样区间里，约 95% 的 GC 短暂停顿不超过这个估算时长；没有暂停样本时显示 —。不是一次完整 GC 回收耗时。"
                  />
                </dt>
                <dd>{milliseconds(interval.gc_pause_p95_ms)}</dd>
              </div>
              <div>
                <dt>
                  <MetricHelp
                    label="Goroutine"
                    explanation="当前 Go 后端有多少个轻量协程，包括正在运行和等待中的；不是操作系统线程数。"
                  />
                </dt>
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
          <section className="monitoring-details" aria-label="运行详情">
            <div className="monitoring-details-heading">
              <h2>运行详情</h2>
              <span>按需展开指标</span>
            </div>
            <RuntimeDetails view={view} />
          </section>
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
      <ThumbnailDiagnosticsCard automatic={automatic} visible={visible} />
    </div>
  );
}

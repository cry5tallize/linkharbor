import { Line } from '@ant-design/plots';
import { Empty } from 'antd';
import { useTheme } from '@/app/theme/context';
import type { MonitoringTrend } from '@/shared/contracts';
import { MetricHelp } from './MetricHelp';

export default function MonitoringCharts({
  points,
  resolutionMS,
}: {
  points: MonitoringTrend[];
  resolutionMS: number;
}) {
  const { dark } = useTheme();
  const charts = [
    {
      title: '堆内存趋势',
      explanation: 'Go 后端堆对象当前占用及每段采样的峰值；不是整个进程或 WebView 占用。',
      unit: 'MiB',
      values: (p: MonitoringTrend) => ({
        当前堆对象: p.heap_bytes / 1048576,
        区间峰值: p.heap_max_bytes / 1048576,
      }),
    },
    {
      title: '分配速率',
      explanation: '每秒新分配的 Go 堆内存，临时对象即使很快回收也会计入；不是内存净增长速度。',
      unit: 'MiB/s',
      values: (p: MonitoringTrend) => ({
        分配速率: p.interval.valid
          ? p.interval.allocated_bytes / (p.interval.duration_ms / 1000) / 1048576
          : null,
      }),
    },
    {
      title: 'GC 暂停',
      explanation:
        '每段采样中约 95% 的 GC 短暂停顿不超过的估算时长；不是一次完整 GC 回收耗时。没有样本会断线。',
      unit: 'ms',
      values: (p: MonitoringTrend) => ({ '暂停 P95': p.interval.gc_pause_p95_ms }),
    },
    {
      title: 'Goroutine 趋势',
      explanation: 'Go 后端轻量协程的数量，显示当前值和采样区间峰值；不是系统线程数。',
      unit: '个',
      values: (p: MonitoringTrend) => ({ Goroutine: p.goroutines, 区间峰值: p.goroutines_max }),
    },
    {
      title: '调度等待',
      explanation: '协程准备好运行以后排队等待 Go 调度的时间；图上是最近区间的 P95 估算。',
      unit: 'ms',
      values: (p: MonitoringTrend) => ({ '调度 P95': p.interval.scheduler_p95_ms }),
    },
    {
      title: 'GC 与锁竞争',
      explanation:
        'GC CPU 是每秒累计用于回收的 CPU 时间，锁等待是所有协程每秒累计的等锁时间；两者可超过墙上经过的时间，都不是一次 GC 的完整回收耗时。',
      unit: 'ms/s',
      values: (p: MonitoringTrend) => ({
        'GC CPU': p.interval.valid
          ? (p.interval.gc_cpu_seconds * 1e6) / p.interval.duration_ms
          : null,
        锁等待: p.interval.valid
          ? (p.interval.mutex_wait_seconds * 1e6) / p.interval.duration_ms
          : null,
      }),
    },
  ];
  return (
    <div className="monitoring-chart-grid">
      {charts.map((chart) => {
        const data: { time: number; value: number; series: string; segment: string }[] = [];
        const segments = new Map<string, number>();
        let previous: MonitoringTrend | undefined;
        for (const p of points) {
          const gap = previous && p.elapsed_ms - previous.elapsed_ms > resolutionMS * 2;
          for (const [series, value] of Object.entries(chart.values(p))) {
            let segment = segments.get(series) || 0;
            if (gap || value == null) segment++;
            segments.set(series, segment);
            if (value != null)
              data.push({ time: p.sampled_at_ms, value, series, segment: series + ':' + segment });
          }
          previous = p;
        }
        return (
          <section key={chart.title} className="monitoring-chart" aria-label={chart.title}>
            <header className="monitoring-chart-heading">
              <MetricHelp label={chart.title} explanation={chart.explanation} />
              <span className="workspace-muted">{chart.unit}</span>
            </header>
            <div
              role="img"
              aria-label={chart.title + '，' + points.length + ' 个采样点；缺失区间不连线'}
            >
              {data.length > 1 ? (
                <Line
                  height={176}
                  theme={dark ? 'classicDark' : 'classic'}
                  data={data}
                  xField="time"
                  yField="value"
                  colorField="series"
                  seriesField="segment"
                  animate={false}
                  scale={{ x: { type: 'time' }, y: { domainMin: 0 } }}
                  axis={{
                    x: {
                      title: false,
                      labelFormatter: (value: number) =>
                        new Date(Number(value)).toLocaleTimeString('zh-CN', {
                          hour: '2-digit',
                          minute: '2-digit',
                        }),
                    },
                    y: { title: false },
                  }}
                  legend={{ color: { position: 'bottom' } }}
                />
              ) : (
                <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="等待更多有效采样" />
              )}
            </div>
          </section>
        );
      })}
    </div>
  );
}

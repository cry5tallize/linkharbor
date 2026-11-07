import { Line } from '@ant-design/plots';
import { Card, Empty } from 'antd';
import { useTheme } from '@/app/theme/context';
import type { MonitoringTrend } from '@/shared/contracts';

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
      unit: 'MiB',
      values: (p: MonitoringTrend) => ({
        当前堆对象: p.heap_bytes / 1048576,
        区间峰值: p.heap_max_bytes / 1048576,
      }),
    },
    {
      title: '分配速率',
      unit: 'MiB/s',
      values: (p: MonitoringTrend) => ({
        分配速率: p.interval.valid
          ? p.interval.allocated_bytes / (p.interval.duration_ms / 1000) / 1048576
          : null,
      }),
    },
    {
      title: 'GC 暂停',
      unit: 'ms',
      values: (p: MonitoringTrend) => ({ '暂停 P95': p.interval.gc_pause_p95_ms }),
    },
    {
      title: 'Goroutine 趋势',
      unit: '个',
      values: (p: MonitoringTrend) => ({ Goroutine: p.goroutines, 区间峰值: p.goroutines_max }),
    },
    {
      title: '调度等待',
      unit: 'ms',
      values: (p: MonitoringTrend) => ({ '调度 P95': p.interval.scheduler_p95_ms }),
    },
    {
      title: 'GC 与锁竞争',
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
          <Card
            key={chart.title}
            className="settings-card monitoring-chart"
            title={chart.title}
            extra={<span className="workspace-muted">{chart.unit}</span>}
          >
            <div
              role="img"
              aria-label={chart.title + '，' + points.length + ' 个采样点；缺失区间不连线'}
            >
              {data.length > 1 ? (
                <Line
                  height={210}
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
          </Card>
        );
      })}
    </div>
  );
}

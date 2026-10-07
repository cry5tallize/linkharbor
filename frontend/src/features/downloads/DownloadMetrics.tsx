import { Collapse, Tooltip } from 'antd';
import { DashboardOutlined } from '@ant-design/icons';
import { formatBytes } from '@/features/notes/labels';
import { useDownloadMetrics, useDownloadConnection } from './progress-store';

function ConnectionStatus() {
  const connected = useDownloadConnection();
  return connected ? null : <span className="download-connection">更新中断</span>;
}
export function DownloadMetrics() {
  const metrics = useDownloadMetrics();
  const max = Math.max(1, ...metrics.history);
  const points = metrics.history
    .map((value, index) => `${(index / 59) * 600},${56 - (value / max) * 50}`)
    .join(' ');
  return (
    <section className="download-metrics" aria-label="下载实时指标">
      <div className="download-metrics-line">
        <DashboardOutlined />
        <Tooltip title="所有正在下载任务的实际网络传输速度">
          <strong>总速度 {formatBytes(Math.round(metrics.speed))}/s</strong>
        </Tooltip>
        <span>下载中 {metrics.running}</span>
        <span>排队 {metrics.queued}</span>
        <span>暂停 {metrics.paused}</span>
        <Tooltip title="当前连接期间新增的网络传输量，包含重试">
          <span>本次传输 {formatBytes(metrics.transferred)}</span>
        </Tooltip>
        <ConnectionStatus />
      </div>
      <Collapse
        ghost
        size="small"
        items={[
          {
            key: 'speed',
            label: '速度趋势',
            children: (
              <div className="download-speed-chart">
                <span>{formatBytes(Math.round(max))}/s</span>
                <svg
                  viewBox="0 0 600 60"
                  role="img"
                  aria-label="最近 60 秒下载速度趋势"
                  preserveAspectRatio="none"
                >
                  <polyline points={points} fill="none" stroke="currentColor" strokeWidth="2" />
                </svg>
                <small>最近 60 秒</small>
              </div>
            ),
          },
        ]}
      />
    </section>
  );
}

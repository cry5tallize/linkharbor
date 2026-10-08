import { useEffect, useId, useRef, useState } from 'react';
import { Button, Tooltip } from 'antd';
import { DownOutlined, UpOutlined, ThunderboltOutlined } from '@ant-design/icons';
import { formatBytes } from '@/features/notes/labels';
import { useWindowNavigationBlocked } from '@/shared/overlay-state';
import { useDownloadMetrics, useDownloadConnection } from './progress-store';
import { downloadMetricsView } from './task-view-state';

const speedLabel = (speed: number) => formatBytes(Math.round(speed)) + '/s';
const width = 260;
const height = 72;

export function DownloadMetrics({ hidden = false }: { hidden?: boolean }) {
  const metrics = useDownloadMetrics();
  const connected = useDownloadConnection();
  const blocked = useWindowNavigationBlocked();
  const [collapsed, setCollapsed] = useState(downloadMetricsView.collapsed);
  const [offset, setOffset] = useState<number | null>(null);
  const contentID = useId();
  const panel = useRef<HTMLElement>(null);
  const restoreFocus = useRef(false);
  useEffect(() => {
    if (!restoreFocus.current) return;
    restoreFocus.current = false;
    panel.current?.querySelector<HTMLButtonElement>('button')?.focus();
  }, [collapsed]);
  const peak = Math.max(0, ...metrics.history);
  const unit = Math.pow(10, Math.floor(Math.log10(peak || 1024)));
  const ceiling = [1, 2, 5, 10]
    .map((step) => step * unit)
    .find((value) => value >= (peak || 1024))!;
  const x = (index: number) => ((60 - metrics.history.length + index) / 59) * width;
  const y = (speed: number) => height - (speed / ceiling) * height;
  const points = metrics.history.map((speed, index) => `${x(index)},${y(speed)}`).join(' ');
  const index =
    offset === null || !metrics.history.length
      ? -1
      : Math.max(0, metrics.history.length - 1 - offset);
  const sample = metrics.history[index];
  const rate = connected ? speedLabel(metrics.speed) : '—';
  const toggle = () => {
    restoreFocus.current = true;
    downloadMetricsView.collapsed = !collapsed;
    setCollapsed(!collapsed);
    setOffset(null);
  };
  if (hidden || blocked) return null;

  return (
    <aside
      ref={panel}
      className={'download-metrics-float' + (collapsed ? ' is-collapsed' : '')}
      aria-label="下载实时指标"
    >
      {collapsed ? (
        <Tooltip title="展开下载指标" placement="left">
          <button
            type="button"
            className="download-metrics-expand"
            aria-label="展开下载指标"
            aria-expanded={false}
            onClick={toggle}
          >
            <ThunderboltOutlined aria-hidden="true" />
            <strong>{rate}</strong>
            <span>{connected ? metrics.running + ' 条下载中' : '连接恢复中'}</span>
            <UpOutlined aria-hidden="true" />
          </button>
        </Tooltip>
      ) : (
        <>
          <header className="download-metrics-heading">
            <span>
              <ThunderboltOutlined aria-hidden="true" /> 下载指标
            </span>
            <span className={'download-metrics-connection' + (connected ? ' is-connected' : '')}>
              <i aria-hidden="true" />
              {connected ? '实时' : '连接恢复中'}
            </span>
            <Tooltip title="收起下载指标">
              <Button
                type="text"
                size="small"
                icon={<DownOutlined />}
                aria-label="收起下载指标"
                aria-expanded={true}
                aria-controls={contentID}
                onClick={toggle}
              />
            </Tooltip>
          </header>
          <div id={contentID} className="download-metrics-body">
            <div className="download-metrics-rate">
              <strong>{rate}</strong>
              <span>总下载速度</span>
            </div>
            <figure className="download-metrics-trend">
              <div className="download-metrics-chart-caption">
                <span>
                  {sample === undefined
                    ? connected
                      ? '最近 60 秒'
                      : '末次连接采样'
                    : `${metrics.history.length - 1 - index} 秒前 · ${speedLabel(sample)}`}
                </span>
                <span>{speedLabel(ceiling)}</span>
              </div>
              <div
                className="download-metrics-plot"
                tabIndex={metrics.history.length ? 0 : -1}
                role="group"
                aria-label="速度采样"
                onBlur={() => setOffset(null)}
                onKeyDown={(event) => {
                  if (!metrics.history.length) return;
                  const current = offset ?? 0;
                  if (event.key === 'ArrowLeft') {
                    event.preventDefault();
                    setOffset(Math.min(metrics.history.length - 1, current + 1));
                  }
                  if (event.key === 'ArrowRight') {
                    event.preventDefault();
                    setOffset(Math.max(0, current - 1));
                  }
                  if (event.key === 'Home') {
                    event.preventDefault();
                    setOffset(metrics.history.length - 1);
                  }
                  if (event.key === 'End') {
                    event.preventDefault();
                    setOffset(0);
                  }
                }}
              >
                <svg
                  viewBox={`0 -4 ${width} ${height + 8}`}
                  preserveAspectRatio="none"
                  role="img"
                  aria-label={
                    metrics.history.length
                      ? `最近60秒下载速度，已采样${metrics.history.length}秒，峰值${speedLabel(peak)}`
                      : '下载速度尚未采样'
                  }
                  onPointerMove={(event) => {
                    if (!metrics.history.length) return;
                    const bounds = event.currentTarget.getBoundingClientRect();
                    const target =
                      Math.round(((event.clientX - bounds.left) / Math.max(1, bounds.width)) * 59) -
                      (60 - metrics.history.length);
                    setOffset(
                      metrics.history.length -
                        1 -
                        Math.max(0, Math.min(metrics.history.length - 1, target)),
                    );
                  }}
                  onPointerLeave={() => setOffset(null)}
                >
                  {[0, height / 2, height].map((position) => (
                    <line
                      key={position}
                      x1="0"
                      x2={width}
                      y1={position}
                      y2={position}
                      className="download-metrics-gridline"
                    />
                  ))}
                  {metrics.history.length > 1 && (
                    <>
                      <polygon
                        points={`${x(0)},${height} ${points} ${width},${height}`}
                        className="download-metrics-chart-fill"
                      />
                      <polyline points={points} className="download-metrics-chart-line" />
                    </>
                  )}
                  {metrics.history.length === 1 && (
                    <circle
                      cx={x(0)}
                      cy={y(metrics.history[0])}
                      r="3"
                      className="download-metrics-chart-dot"
                    />
                  )}
                  {sample !== undefined && (
                    <>
                      <line
                        x1={x(index)}
                        x2={x(index)}
                        y1="0"
                        y2={height}
                        className="download-metrics-chart-cursor"
                      />
                      <circle
                        cx={x(index)}
                        cy={y(sample)}
                        r="3"
                        className="download-metrics-chart-dot"
                      />
                    </>
                  )}
                </svg>
                {!metrics.history.length && (
                  <span className="download-metrics-no-samples">等待速度采样</span>
                )}
              </div>
              <figcaption>
                <span>60 秒前</span>
                <span>{connected ? '现在' : '最后采样'}</span>
              </figcaption>
            </figure>
            <dl className="download-metrics-values">
              <div>
                <dt>下载中</dt>
                <dd>{connected ? metrics.running : '—'}</dd>
              </div>
              <Tooltip title="排队、准备及等待重试的任务">
                <div>
                  <dt>排队 / 准备</dt>
                  <dd>{connected ? metrics.queued : '—'}</dd>
                </div>
              </Tooltip>
              <Tooltip title="当前连接期间新增网络传输量，包含重试，不包含历史文件复用">
                <div>
                  <dt>本次传输</dt>
                  <dd>{formatBytes(metrics.transferred)}</dd>
                </div>
              </Tooltip>
            </dl>
            <table className="sr-only">
              <caption>下载速度采样</caption>
              <thead>
                <tr>
                  <th>距今秒数</th>
                  <th>速度</th>
                </tr>
              </thead>
              <tbody>
                {metrics.history.map((speed, index) => (
                  <tr key={index}>
                    <td>{metrics.history.length - 1 - index}</td>
                    <td>{speedLabel(speed)}</td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        </>
      )}
    </aside>
  );
}

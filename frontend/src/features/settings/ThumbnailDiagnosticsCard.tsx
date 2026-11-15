import { Fragment, useState } from 'react';
import { useQuery } from '@tanstack/react-query';
import { Alert, Button, Card, Empty, Segmented, Skeleton } from 'antd';
import { DownOutlined, ReloadOutlined, VideoCameraOutlined } from '@ant-design/icons';
import type { VideoThumbnailDiagnostics } from '@/shared/contracts';
import { formatBytes } from '@/features/notes/labels';
import { getThumbnailDiagnostics } from './api';

type Summary = VideoThumbnailDiagnostics['session'];
const number = (value: number) => value.toLocaleString('zh-CN');
const duration = (value: number, samples = 1) =>
  samples <= 0
    ? '—'
    : value < 1
      ? '<1 ms'
      : value >= 1000
        ? `${(value / 1000).toFixed(2)} s`
        : `${number(Math.round(value * 10) / 10)} ms`;
const rate = (value: number, total: number) =>
  total > 0 ? `${((value / total) * 100).toFixed(1)}%` : '—';
const time = (value: number) => new Date(value).toLocaleTimeString('zh-CN', { hour12: false });

const outcomes: Record<string, { label: string; tone: string }> = {
  native_success: { label: '原生成功', tone: 'native' },
  ffmpeg_fallback_success: { label: '兜底成功', tone: 'fallback' },
  ffmpeg_success: { label: 'FFmpeg 成功', tone: 'fallback' },
  failed: { label: '提取失败', tone: 'failed' },
  canceled: { label: '已取消', tone: 'neutral' },
  timed_out: { label: '已超时', tone: 'neutral' },
};
const reasons: Record<string, string> = {
  container_unsupported: '容器不支持',
  codec_or_parameters: '编码或参数集不支持',
  native_unsupported: '原生解码不支持',
  format_unsupported: '位深或色度不支持',
  color_unsupported: '色彩格式需由 FFmpeg 处理',
  pixel_limit: '画面尺寸超过原生处理上限',
  metadata_limit: '容器元数据超过处理上限',
  sample_limit: '视频样本超过处理上限',
  sample_offset: '样本偏移不支持',
  parse_error: '容器或样本解析失败',
  decode_error: '原生解码失败',
  frame_unsupported: '没有可独立解码的关键帧',
  output_invalid: '图像校验失败',
  cache_write: '缩略图缓存写入失败',
  provider_unavailable: '提取工具不可用',
  provider_error: '提取过程出错',
  input_unavailable: '本地文件不可读',
};

export function ThumbnailDiagnosticsCard({
  automatic = true,
  visible = true,
}: {
  automatic?: boolean;
  visible?: boolean;
}) {
  const [scope, setScope] = useState<'session' | 'lifetime'>('session');
  const query = useQuery({
    queryKey: ['thumbnail-diagnostics'],
    queryFn: ({ signal }) => getThumbnailDiagnostics(signal),
    enabled: visible,
    refetchInterval: automatic && visible ? 5000 : false,
    refetchOnWindowFocus: automatic && visible,
    retry: false,
  });
  const value = query.data;
  const selectedScope = value?.persistent ? scope : 'session';
  return (
    <Card
      className="settings-card thumbnail-diagnostics-card"
      title={
        <span className="settings-card-title">
          <VideoCameraOutlined aria-hidden="true" />
          视频缩略图诊断
        </span>
      }
      extra={
        value && (
          <span className={`thumbnail-environment ${value.ffmpeg_available ? 'is-available' : ''}`}>
            <span aria-hidden="true" />
            FFmpeg {value.ffmpeg_available ? '可用' : '未找到'}
          </span>
        )
      }
    >
      <div className="thumbnail-toolbar">
        <div>
          <Segmented
            aria-label="缩略图统计范围"
            value={selectedScope}
            onChange={setScope}
            options={[
              { label: '本次运行', value: 'session' },
              { label: '历史累计', value: 'lifetime', disabled: !value?.persistent },
            ]}
          />
          <span className="thumbnail-scope-note">
            {selectedScope === 'session'
              ? '启动后累计 · 缓存命中不计入'
              : '跨重启保留 · 最近记录最多保留 30 天'}
          </span>
        </div>
        <Button
          type="text"
          icon={<ReloadOutlined />}
          aria-label="刷新视频缩略图诊断"
          loading={query.isFetching}
          disabled={!visible}
          onClick={() => void query.refetch()}
        >
          刷新
        </Button>
      </div>
      {query.isError && (
        <Alert
          type="warning"
          showIcon
          title={value ? '刷新失败，保留上次诊断' : '缩略图诊断暂时不可用'}
          description={query.error.message}
          action={<Button onClick={() => void query.refetch()}>重试</Button>}
        />
      )}
      {value?.persistence_error && (
        <Alert
          type="warning"
          showIcon
          title="历史统计暂时无法保存"
          description={value.persistence_error}
        />
      )}
      {!!value?.dropped && (
        <Alert
          type="warning"
          showIcon
          title={`有 ${number(value.dropped)} 条记录未进入历史统计`}
          description="待写队列已满；本次运行计数仍完整，历史累计存在缺口。"
        />
      )}
      {value ? (
        <ThumbnailDiagnosticsContent key={selectedScope} value={value[selectedScope]} />
      ) : query.isPending ? (
        <Skeleton active paragraph={{ rows: 5 }} />
      ) : null}
      {value && (
        <div className="thumbnail-footer">
          <span>
            {value.persistent
              ? value.pending
                ? `${number(value.pending)} 条记录等待保存`
                : '历史统计已保存'
              : '仅保留本次运行统计'}
          </span>
          <details>
            <summary>提取环境</summary>
            <p>原生提取优先，无法处理时由 FFmpeg 兜底。</p>
            <p>
              {value.ffmpeg_version ||
                (value.ffmpeg_available
                  ? 'FFmpeg 版本暂不可用'
                  : '未检测到 FFmpeg，部分视频可能无法提取缩略图。')}
            </p>
          </details>
        </div>
      )}
    </Card>
  );
}

function ThumbnailDiagnosticsContent({ value }: { value: Summary }) {
  const [expanded, setExpanded] = useState<string | null>(null);
  const recent = [...(value.recent || [])].reverse().slice(0, 8);
  const parts = [
    { name: '原生成功', count: value.native_successes, tone: 'native' },
    { name: 'FFmpeg 成功', count: value.ffmpeg_successes, tone: 'fallback' },
    { name: '最终失败', count: value.failures, tone: 'failed' },
    { name: '取消 / 超时', count: value.cancellations, tone: 'neutral' },
  ];
  return (
    <>
      <div className="thumbnail-codecs" role="group" aria-label="编码提取次数">
        <div>
          <span>H.264</span>
          <strong>{number(value.h264_attempts ?? 0)}</strong>
          <span>次提取</span>
        </div>
        <div>
          <span>H.265</span>
          <strong>{number(value.h265_attempts ?? 0)}</strong>
          <span>次提取</span>
        </div>
        <small>
          {value.codec_stats_since_ms
            ? `编码分类自 ${new Date(value.codec_stats_since_ms).toLocaleString('zh-CN', { year: 'numeric', month: '2-digit', day: '2-digit', hour: '2-digit', minute: '2-digit', hour12: false })} 起统计`
            : '编码分类从本次升级后开始统计'}
        </small>
      </div>
      <div className="thumbnail-summary">
        <div className="thumbnail-coverage">
          <span>原生提取成功率</span>
          <strong>{rate(value.native_successes, value.native_attempts)}</strong>
          <small>
            成功 {number(value.native_successes)} / 尝试 {number(value.native_attempts)}
          </small>
        </div>
        <div className="thumbnail-outcomes">
          <div className="thumbnail-outcomes-heading">
            <span>提取结果</span>
            <span>共 {number(value.attempts)} 次</span>
          </div>
          <div
            className="thumbnail-outcome-bar"
            role="img"
            aria-label={parts.map((p) => `${p.name} ${p.count} 次`).join('，')}
          >
            {parts
              .filter((p) => p.count > 0)
              .map((p) => (
                <span
                  key={p.tone}
                  className={`thumbnail-tone-${p.tone}`}
                  style={{ flexGrow: p.count }}
                />
              ))}
          </div>
          <div className="thumbnail-outcome-legend">
            {parts.map((p) => (
              <span key={p.tone}>
                <i className={`thumbnail-tone-${p.tone}`} aria-hidden="true" />
                {p.name}
                <b>{number(p.count)}</b>
              </span>
            ))}
          </div>
          <p>
            FFmpeg 兜底 {number(value.fallbacks)} 次<span>·</span>兜底率{' '}
            {rate(value.fallbacks, value.native_attempts)}
          </p>
        </div>
      </div>
      <dl className="thumbnail-timings">
        <div>
          <dt>原生平均耗时</dt>
          <dd>{duration(value.native_average_duration_ms, value.native_attempts)}</dd>
          <small>{number(value.native_attempts)} 次尝试</small>
        </div>
        <div>
          <dt>FFmpeg 平均耗时</dt>
          <dd>{duration(value.ffmpeg_average_duration_ms, value.ffmpeg_attempts)}</dd>
          <small>{number(value.ffmpeg_attempts)} 次尝试</small>
        </div>
        <div>
          <dt>最近总耗时</dt>
          <dd>{duration(value.last_total_duration_ms, value.attempts)}</dd>
          <small>{recent[0] ? time(recent[0].at_ms) : '等待首次提取'}</small>
        </div>
      </dl>
      <div className="thumbnail-recent-heading">
        <h3>最近提取</h3>
        <span>最近 {recent.length} 条</span>
      </div>
      {recent.length ? (
        <div className="thumbnail-table-wrap">
          <table className="thumbnail-table">
            <caption className="sr-only">最近视频缩略图提取结果</caption>
            <thead>
              <tr>
                <th scope="col">时间</th>
                <th scope="col">视频格式</th>
                <th scope="col">结果</th>
                <th scope="col">总耗时</th>
                <th scope="col">
                  <span className="sr-only">详情</span>
                </th>
              </tr>
            </thead>
            <tbody>
              {recent.map((a, i) => {
                const key = a.id || `${a.at_ms}-${i}`;
                const open = expanded === key;
                const status = outcomes[a.status] || { label: '未知结果', tone: 'neutral' };
                return (
                  <Fragment key={key}>
                    <tr className={open ? 'is-expanded' : ''}>
                      <td>
                        <time
                          dateTime={new Date(a.at_ms).toISOString()}
                          title={new Date(a.at_ms).toLocaleString('zh-CN')}
                        >
                          {time(a.at_ms)}
                        </time>
                      </td>
                      <td>
                        <span className="thumbnail-format">
                          {a.container.toUpperCase()}
                          <small>{a.codec?.toUpperCase() || '编码未知'}</small>
                        </span>
                      </td>
                      <td>
                        <span className={`thumbnail-status thumbnail-status-${status.tone}`}>
                          {status.label}
                        </span>
                      </td>
                      <td>{duration(a.total_duration_ms)}</td>
                      <td>
                        <button
                          className="thumbnail-expand"
                          aria-label={`${open ? '收起' : '展开'}提取详情 ${i + 1}`}
                          aria-expanded={open}
                          aria-controls={`thumbnail-attempt-${i}`}
                          onClick={() => setExpanded(open ? null : key)}
                        >
                          <DownOutlined aria-hidden="true" />
                        </button>
                      </td>
                    </tr>
                    {open && (
                      <tr id={`thumbnail-attempt-${i}`} className="thumbnail-expanded-row">
                        <td colSpan={5}>
                          <dl>
                            <div>
                              <dt>原生耗时</dt>
                              <dd>{duration(a.native_duration_ms, a.native_attempted ? 1 : 0)}</dd>
                            </div>
                            <div>
                              <dt>FFmpeg 耗时</dt>
                              <dd>{duration(a.ffmpeg_duration_ms, a.ffmpeg_attempted ? 1 : 0)}</dd>
                            </div>
                            <div>
                              <dt>输出大小</dt>
                              <dd>{a.output_bytes > 0 ? formatBytes(a.output_bytes) : '—'}</dd>
                            </div>
                            <div>
                              <dt>最终提取器</dt>
                              <dd>
                                {a.final_provider === 'pure_go'
                                  ? '原生 Go'
                                  : a.final_provider === 'ffmpeg'
                                    ? 'FFmpeg'
                                    : '—'}
                              </dd>
                            </div>
                          </dl>
                          {a.fallback_reason && (
                            <p>兜底或失败原因：{reasons[a.fallback_reason] || '其他提取错误'}</p>
                          )}
                        </td>
                      </tr>
                    )}
                  </Fragment>
                );
              })}
            </tbody>
          </table>
        </div>
      ) : (
        <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="尚未生成视频缩略图" />
      )}
    </>
  );
}

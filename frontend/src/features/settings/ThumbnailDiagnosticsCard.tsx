import { useQuery } from '@tanstack/react-query';
import { Alert, Button, Card, Descriptions, Empty, Space, Statistic, Tag, Typography } from 'antd';
import { ReloadOutlined } from '@ant-design/icons';
import type { VideoThumbnailDiagnostics } from '@/shared/contracts';
import { getThumbnailDiagnostics } from './api';

const number = (value: number) => value.toLocaleString('zh-CN');
const duration = (value: number) => (value > 0 ? `${number(value)} ms` : '暂无数据');

function outcomeTag(status: string) {
  switch (status) {
    case 'native_success':
      return <Tag color="success">纯 Go成功</Tag>;
    case 'ffmpeg_fallback_success':
      return <Tag color="processing">FFmpeg 兜底成功</Tag>;
    case 'ffmpeg_success':
      return <Tag color="processing">FFmpeg成功</Tag>;
    case 'canceled':
      return <Tag>已取消</Tag>;
    default:
      return <Tag color="error">两者失败</Tag>;
  }
}

function fallbackRate(value: VideoThumbnailDiagnostics) {
  if (value.native_attempts <= 0) return '暂无数据';
  return `${((value.fallbacks / value.native_attempts) * 100).toFixed(1)}%`;
}

export function ThumbnailDiagnosticsCard() {
  const query = useQuery({
    queryKey: ['thumbnail-diagnostics'],
    queryFn: ({ signal }) => getThumbnailDiagnostics(signal),
    refetchInterval: 3000,
    refetchOnWindowFocus: true,
  });
  const value = query.data;
  return (
    <Card
      className="settings-card thumbnail-diagnostics-card"
      title="视频缩略图诊断"
      extra={
        <Button
          type="text"
          icon={<ReloadOutlined />}
          aria-label="刷新视频缩略图诊断"
          loading={query.isFetching}
          onClick={() => void query.refetch()}
        />
      }
    >
      <Typography.Paragraph type="secondary">
        仅显示本次应用运行期间的 provider 触发情况；读取诊断不会读取媒体或启动 FFmpeg。
      </Typography.Paragraph>
      {query.isError ? (
        <Alert
          type="error"
          showIcon
          message="缩略图诊断暂时不可用"
          description={(query.error as Error).message}
        />
      ) : value ? (
        <ThumbnailDiagnosticsContent value={value} />
      ) : (
        <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="正在读取诊断" />
      )}
    </Card>
  );
}

function ThumbnailDiagnosticsContent({ value }: { value: VideoThumbnailDiagnostics }) {
  return (
    <>
      <Space wrap size={[24, 16]} className="thumbnail-diagnostics-statistics">
        <Statistic title="纯 Go尝试" value={value.native_attempts} />
        <Statistic title="纯 Go成功" value={value.native_successes} />
        <Statistic title="FFmpeg 兜底" value={value.fallbacks} />
        <Statistic title="最终失败" value={value.failures} />
        <Statistic title="兜底率" value={fallbackRate(value)} />
      </Space>
      <Descriptions
        size="small"
        column={1}
        className="thumbnail-diagnostics-details"
        items={[
          {
            key: 'ffmpeg',
            label: 'FFmpeg 状态',
            children: value.ffmpeg_available ? (
              <Space size={6}>
                <Tag color="success">可用</Tag>
                {value.ffmpeg_version ? (
                  <Typography.Text type="secondary">{value.ffmpeg_version}</Typography.Text>
                ) : null}
              </Space>
            ) : (
              <Tag>未找到</Tag>
            ),
          },
          {
            key: 'native-average',
            label: '纯 Go平均耗时',
            children: duration(value.native_average_duration_ms),
          },
          {
            key: 'ffmpeg-average',
            label: 'FFmpeg平均耗时',
            children: duration(value.ffmpeg_average_duration_ms),
          },
          {
            key: 'last-total',
            label: '最近总耗时',
            children: duration(value.last_total_duration_ms),
          },
          {
            key: 'native-duration',
            label: '最近纯 Go耗时',
            children: duration(value.recent?.at(-1)?.native_duration_ms ?? 0),
          },
          {
            key: 'ffmpeg-duration',
            label: '最近 FFmpeg耗时',
            children: duration(value.recent?.at(-1)?.ffmpeg_duration_ms ?? 0),
          },
          { key: 'lifetime', label: '统计范围', children: '当前进程；应用重启后清零' },
        ]}
      />
      <Typography.Title level={5}>最近结果</Typography.Title>
      {value.recent?.length ? (
        <Space direction="vertical" size={8} style={{ width: '100%' }}>
          {[...value.recent]
            .reverse()
            .slice(0, 8)
            .map((attempt, index) => (
              <Descriptions
                key={`${attempt.at_ms}-${index}`}
                size="small"
                column={{ xs: 1, sm: 2, md: 3 }}
                items={[
                  { key: 'container', label: '容器', children: attempt.container || 'unknown' },
                  { key: 'codec', label: 'Codec', children: attempt.codec || 'unknown' },
                  { key: 'provider', label: '结果', children: outcomeTag(attempt.status) },
                  {
                    key: 'reason',
                    label: 'Fallback 原因',
                    children: attempt.fallback_reason || '—',
                  },
                  {
                    key: 'duration',
                    label: '总耗时',
                    children: duration(attempt.total_duration_ms),
                  },
                  {
                    key: 'bytes',
                    label: '输出',
                    children: attempt.output_bytes > 0 ? `${number(attempt.output_bytes)} B` : '—',
                  },
                ]}
              />
            ))}
        </Space>
      ) : (
        <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="尚未生成视频缩略图" />
      )}
    </>
  );
}

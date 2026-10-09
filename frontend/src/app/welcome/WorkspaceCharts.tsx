import { Line, Column } from '@ant-design/plots';
import { Card, Collapse, Empty, Statistic, Table, Tag } from 'antd';
import { useNavigate } from 'react-router';
import { useTheme } from '@/app/theme/context';
import { formatBytes } from '@/features/notes/labels';
import type { WorkspaceSnapshot } from '@/shared/contracts';

export default function WorkspaceCharts({
  history,
  historyAtMS,
  sampledAtMS,
  connected,
  trend,
  running,
  queued,
  speed,
}: {
  history: number[];
  historyAtMS: number[];
  sampledAtMS: number;
  connected: boolean;
  trend: NonNullable<WorkspaceSnapshot['trend']>;
  running: number;
  queued: number;
  speed: number;
}) {
  const { dark } = useTheme();
  const navigate = useNavigate();
  const theme = dark ? 'classicDark' : 'classic';
  const live = history.map((value, index) => ({
    second: Math.round((historyAtMS[index] - sampledAtMS) / 1000),
    speed: value / 1024,
  }));
  const days = trend.map((d) => ({
    ...d,
    day: new Date(d.start_ms).toLocaleDateString('zh-CN', { month: '2-digit', day: '2-digit' }),
  }));
  const daily = days.flatMap((d) => [
    { day: d.day, result: '成功', count: d.succeeded },
    { day: d.day, result: '部分完成', count: d.partial },
    { day: d.day, result: '失败', count: d.failed },
    { day: d.day, result: '取消', count: d.canceled },
  ]);
  return (
    <div className="dashboard-chart-grid">
      <Card
        size="small"
        title="实时下载"
        extra={<Tag color={connected ? 'green' : 'default'}>{connected ? '已连接' : '未连接'}</Tag>}
        className="dashboard-chart"
      >
        <div className="chart-live-summary">
          <Statistic
            title="总速度"
            value={connected ? formatBytes(Math.round(speed)) + '/s' : '—'}
          />
          <span>
            {running} 运行 · {queued} 排队
          </span>
        </div>
        <div
          className="chart-plot"
          role="img"
          aria-label={'下载速度趋势，' + history.length + ' 个有效采样'}
        >
          {live.length > 1 ? (
            <Line
              height={200}
              theme={theme}
              data={live}
              xField="second"
              yField="speed"
              animate={false}
              axis={{ x: { title: false }, y: { title: 'KB/s' } }}
              scale={{ color: { range: ['#2b9d88'] }, y: { domainMin: 0 } }}
            />
          ) : (
            <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="暂无速度采样" />
          )}
        </div>
        {!!live.length && (
          <Collapse
            ghost
            size="small"
            items={[
              {
                key: 'samples',
                label: '采样数据',
                children: (
                  <Table
                    size="small"
                    rowKey="second"
                    pagination={{ pageSize: 10 }}
                    dataSource={live}
                    columns={[
                      { title: '秒前', dataIndex: 'second' },
                      {
                        title: '速度',
                        dataIndex: 'speed',
                        render: (v: number) => formatBytes(Math.round(v * 1024)) + '/s',
                      },
                    ]}
                  />
                ),
              },
            ]}
          />
        )}
      </Card>
      <Card
        size="small"
        title="近7日完成结果"
        className="dashboard-chart"
        extra={
          <span>
            {days.reduce((n, d) => n + d.succeeded + d.partial + d.failed + d.canceled, 0)} 条
          </span>
        }
      >
        <div className="chart-plot chart-daily" role="img" aria-label="近7日下载完成结果">
          {daily.some((d) => d.count > 0) ? (
            <Column
              height={250}
              theme={theme}
              data={daily}
              xField="day"
              yField="count"
              colorField="result"
              stack
              animate={false}
              scale={{
                color: {
                  domain: ['成功', '部分完成', '失败', '取消'],
                  range: ['#2b9d88', '#d5a24a', '#d75a69', '#8c8c92'],
                },
              }}
              axis={{ x: { title: false }, y: { title: false } }}
              legend={{ color: { position: 'bottom' } }}
              onReady={(chart) => {
                chart.on(
                  'element:click',
                  (event: { data?: { data?: { day?: string; result?: string } } }) => {
                    const d = days.find((v) => v.day === event.data?.data?.day);
                    if (d) {
                      const state = { 成功: 6, 部分完成: 7, 失败: 8, 取消: 9 }[
                        event.data?.data?.result as '成功'
                      ];
                      void navigate(
                        '/downloads?group=finished&since=' +
                          d.start_ms +
                          '&until=' +
                          d.end_ms +
                          (state ? '&state=' + state : ''),
                      );
                    }
                  },
                );
              }}
            />
          ) : (
            <Empty image={Empty.PRESENTED_IMAGE_SIMPLE} description="近7日暂无完成记录" />
          )}
        </div>
        {!!days.length && (
          <Collapse
            ghost
            size="small"
            items={[
              {
                key: 'days',
                label: '每日数据',
                children: (
                  <Table
                    size="small"
                    rowKey="start_ms"
                    pagination={false}
                    dataSource={days}
                    columns={[
                      { title: '日期', dataIndex: 'day' },
                      { title: '成功', dataIndex: 'succeeded' },
                      { title: '部分', dataIndex: 'partial' },
                      { title: '失败', dataIndex: 'failed' },
                      { title: '取消', dataIndex: 'canceled' },
                    ]}
                  />
                ),
              },
            ]}
          />
        )}
      </Card>
    </div>
  );
}

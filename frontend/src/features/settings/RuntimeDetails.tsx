import { Collapse, Statistic } from 'antd';
import type { MonitoringView } from '@/shared/contracts';
import { formatBytes } from '@/features/notes/labels';
import { MetricHelp } from './MetricHelp';
import { milliseconds } from './monitoring-metrics';

const number = (value: number) => value.toLocaleString('zh-CN', { maximumFractionDigits: 2 });

type Metric = { key: string; label: string; explanation: string; value: string };

function MetricGroup({ title, metrics }: { title: string; metrics: Metric[] }) {
  return (
    <section className="monitoring-stat-group" aria-label={title}>
      <div className="monitoring-stat-grid">
        {metrics.map(({ key, label, explanation, value }) => (
          <Statistic
            key={key}
            className="monitoring-stat"
            title={<MetricHelp label={label} explanation={explanation} />}
            value={value}
          />
        ))}
      </div>
    </section>
  );
}

export function RuntimeDetails({ view }: { view: MonitoringView }) {
  const { latest, unsupported } = view;
  const p = latest.runtime;
  const interval = latest.interval;
  const memory: Metric[] = [
    {
      key: 'mapped',
      label: 'Go 映射内存',
      explanation: 'Go 向系统管理的内存总量，不等于应用进程占用，也不包括 WebView 的内存。',
      value: formatBytes(p.mapped_bytes),
    },
    {
      key: 'free',
      label: '堆空闲 / 未用空间',
      explanation:
        '前者是堆里已空出的空间，后者是已经留给堆但暂时没存对象的空间；都不等于已还给系统的内存。',
      value: `${formatBytes(p.heap_free_bytes)} / ${formatBytes(p.heap_unused_bytes)}`,
    },
    {
      key: 'released',
      label: '堆已归还系统',
      explanation: 'Go 已将不用的堆内存交还给操作系统，不再计入当前保留的堆空间。',
      value: formatBytes(p.heap_released_bytes),
    },
    {
      key: 'stack',
      label: '栈内存',
      explanation: 'Go 用来保存函数调用和临时变量的内存，不是堆对象占用。',
      value: formatBytes(p.stack_bytes),
    },
    {
      key: 'metadata',
      label: '运行时元数据',
      explanation: 'Go 管理内存和对象时自己使用的辅助信息占用。',
      value: formatBytes(p.metadata_bytes),
    },
    {
      key: 'objects',
      label: '当前堆对象数',
      explanation: '目前 Go 堆里还占着空间的对象数量，可能包括尚未清扫的对象。',
      value: number(p.heap_objects),
    },
    {
      key: 'allocated',
      label: '累计分配 / 释放',
      explanation: '程序启动以来，Go 堆一共分配和释放了多少字节；是累计流量，不是当前内存占用。',
      value: `${formatBytes(p.allocated_bytes)} / ${formatBytes(p.freed_bytes)}`,
    },
    {
      key: 'object-total',
      label: '累计分配 / 释放对象',
      explanation: '程序启动以来一共创建和释放了多少个堆对象，不是当前还存在的对象数。',
      value: `${number(p.allocated_objects)} / ${number(p.freed_objects)}`,
    },
  ];
  const gc: Metric[] = [
    {
      key: 'cycles',
      label: '自动 / 强制 GC',
      explanation:
        'Go 自己触发的回收次数 / 程序主动要求的回收次数；不是暂停次数，也不是每次回收耗时。',
      value: `${number(p.gc_automatic)} / ${number(p.gc_forced)}`,
    },
    {
      key: 'goal',
      label: 'GC 堆目标',
      explanation: 'Go 计划在堆增长到这个量附近时启动下一轮回收，不是固定内存上限。',
      value: formatBytes(p.heap_goal_bytes),
    },
    {
      key: 'gogc',
      label: 'GOGC',
      explanation: '控制 Go 堆增长多少后倾向于再次回收的参数；数值越大，通常越晚回收。',
      value: p.gogc === 18446744073709552000 ? '关闭' : number(p.gogc) + '%',
    },
    {
      key: 'limit',
      label: 'Go 内存软上限',
      explanation: 'Go 尝试控制自身内存的目标上限，并非操作系统硬限制；未设置时显示“未设置”。',
      value: p.memory_limit_bytes === null ? '未设置' : formatBytes(p.memory_limit_bytes),
    },
    {
      key: 'percentiles',
      label: '暂停 P50 / P95 / P99',
      explanation:
        '最近有效采样区间里，约 50% / 95% / 99% 的 GC 短暂停顿不超过对应时长（按直方图桶估算）。不是一次完整 GC 从开始到结束的耗时；没有样本显示 —。',
      value: [interval.gc_pause_p50_ms, interval.gc_pause_p95_ms, interval.gc_pause_p99_ms]
        .map(milliseconds)
        .join(' / '),
    },
    {
      key: 'samples',
      label: '区间暂停样本数',
      explanation: '最近有效采样区间记录到的 GC 暂停片段数；一次 GC 可以有不止一个暂停片段。',
      value: number(interval.gc_pause_samples),
    },
    {
      key: 'cpu',
      label: '累计 GC / Assist CPU',
      explanation:
        '启动以来回收工作合计占用的 CPU 时间 / 其中程序协助回收所用的 CPU 时间；多个核心可同时累加，不等于墙上经过的时间，也不是单次回收耗时。',
      value: `${number(p.gc_cpu_seconds)} / ${number(p.gc_assist_seconds)} CPU-s`,
    },
    {
      key: 'cpu-share',
      label: '区间 GC CPU 占比',
      explanation:
        '最近有效采样区间里，GC CPU 时间占 Go 运行时统计的总 CPU 时间的比例；不是 GC 暂停比例，也不是操作系统显示的进程 CPU 占用。',
      value:
        interval.valid && interval.cpu_seconds > 0
          ? number((interval.gc_cpu_seconds / interval.cpu_seconds) * 100) + '%'
          : '—',
    },
  ];
  const scheduling: Metric[] = [
    {
      key: 'uptime',
      label: '监控运行时长',
      explanation: '从本次应用启动监控到采样时经过的时间；重启后重新计时。',
      value: number(latest.elapsed_ms / 60000) + ' 分钟',
    },
    {
      key: 'go',
      label: 'Go 版本',
      explanation: '本次后端使用的 Go 运行时版本，可能影响哪些指标能被采集。',
      value: view.go_version,
    },
    {
      key: 'procs',
      label: 'GOMAXPROCS',
      explanation: 'Go 同时执行代码的最大逻辑处理器数，不是当前活跃线程数。',
      value: number(p.gomaxprocs),
    },
    {
      key: 'sched',
      label: '区间调度等待 P95 / P99',
      explanation:
        '协程已准备好运行后，在 Go 调度队列里等待的时间；约 95% / 99% 的样本不超过对应估算值。',
      value: `${milliseconds(interval.scheduler_p95_ms)} / ${milliseconds(interval.scheduler_p99_ms)}`,
    },
    {
      key: 'mutex',
      label: '累计锁等待',
      explanation:
        '启动以来所有协程等锁的时间加总；多个协程同时等会一起累加，所以可能超过程序实际运行时间。',
      value: number(p.mutex_wait_seconds) + ' s',
    },
    {
      key: 'mutex-delta',
      label: '区间锁等待增量',
      explanation: '最近有效采样区间里新增的协程等锁时间总和，不是单次请求的耗时。',
      value: interval.valid ? milliseconds(interval.mutex_wait_seconds * 1000) : '—',
    },
  ];
  const collector: Metric[] = [
    {
      key: 'cost',
      label: '本次采集耗时',
      explanation: '后台收集这一份快照实际花的时间，不是页面加载时间。',
      value: milliseconds(latest.collection_ms),
    },
    {
      key: 'missed',
      label: '漏采次数',
      explanation: '监控发现采样间隔过长时估算的漏掉次数，例如电脑休眠后；不是 GC 次数。',
      value: number(latest.missed_samples),
    },
    {
      key: 'points',
      label: '明细 / 分钟历史点数',
      explanation: '内存里保留了多少条 5 秒原始采样 / 多少条已完成的分钟汇总。',
      value: `${view.raw_points} / ${view.minute_points}`,
    },
    {
      key: 'retention',
      label: '保留策略',
      explanation: '细粒度采样最多保留 2 小时，按分钟汇总最多保留 24 小时；重启后清空。',
      value: '5 秒 × 2 小时；1 分钟 × 24 小时',
    },
    {
      key: 'unsupported',
      label: '不支持的指标',
      explanation: '本机 Go 版本无法提供的运行时指标名称；相应数值不能理解为测得的零。',
      value: unsupported?.length ? unsupported.join('、') : '无',
    },
  ];

  const database = !latest.business_error && (
    <div className="monitoring-table-wrap">
      <table className="monitoring-table">
        <caption>累计等待并非 SQL 执行耗时</caption>
        <thead>
          <tr>
            <th scope="col">连接池</th>
            {[
              {
                label: '打开 / 上限',
                explanation: '当前已打开的数据库连接数 / 允许打开的最大连接数。',
              },
              { label: '使用中', explanation: '正在被请求使用的数据库连接数。' },
              {
                label: '空闲',
                explanation: '已打开但暂时没被使用、可供后续请求复用的连接数。',
              },
              {
                label: '等待次数',
                explanation: '启动以来因连接池没有空闲连接而等待的累计次数。',
              },
              {
                label: '累计等待',
                explanation: '启动以来等数据库连接的时间总和，不是执行 SQL 花的时间。',
              },
            ].map(({ label, explanation }) => (
              <th key={label} scope="col">
                <MetricHelp label={label} explanation={explanation} />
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
  );

  return (
    <>
      <Collapse
        className="monitoring-detail-groups"
        ghost
        size="small"
        items={[
          {
            key: 'memory',
            label: '内存与分配',
            children: <MetricGroup title="内存与分配" metrics={memory} />,
          },
          { key: 'gc', label: '垃圾回收', children: <MetricGroup title="垃圾回收" metrics={gc} /> },
          {
            key: 'scheduling',
            label: '调度与运行状态',
            children: <MetricGroup title="调度与运行状态" metrics={scheduling} />,
          },
          ...(database ? [{ key: 'database', label: '数据库连接池', children: database }] : []),
          {
            key: 'collector',
            label: '采集器',
            children: <MetricGroup title="采集器" metrics={collector} />,
          },
        ]}
      />
      <p className="monitoring-footnote">
        指标只覆盖 Go 后端，不包括 WebView。GC 暂停与 GC CPU 均不是一次完整回收的总耗时。
      </p>
    </>
  );
}

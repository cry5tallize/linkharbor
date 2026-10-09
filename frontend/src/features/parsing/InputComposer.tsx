import { useRef, useState } from 'react';
import {
  Alert,
  App,
  Button,
  Collapse,
  DatePicker,
  Input,
  InputNumber,
  Select,
  Space,
  Switch,
} from 'antd';
import { ArrowRightOutlined, UploadOutlined, SlidersOutlined } from '@ant-design/icons';
import { useMutation } from '@tanstack/react-query';
import { Link } from 'react-router';
import {
  AccountMode,
  AccountStatus,
  CacheMode,
  CollectionMode,
  LiveFilter,
  NoteKind,
  type Account,
  type CollectionConfig,
  type CollectionJob,
} from '@/shared/contracts';
import { AppModal } from '@/shared/components/AppModal';
import { startCollection } from './api';
import { inspectInput } from './input';
import { reparseFeedback } from '@/shared/reparse-feedback-store';

type Props = {
  mode?: CollectionMode;
  onMode?: (mode: CollectionMode) => void;
  defaults: CollectionConfig;
  accounts: Account[];
  onCreated: (job: CollectionJob) => void;
};
let savedDraft = '';
export function InputComposer({ defaults, accounts, onCreated }: Props) {
  const { message } = App.useApp();
  const [text, setText] = useState(savedDraft);
  const [accountID, setAccountID] = useState('');
  const [config, setConfig] = useState(defaults);
  const [optionsOpen, setOptionsOpen] = useState(false);
  const request = useRef({ key: '', id: '' });
  const file = useRef<HTMLInputElement>(null);
  const available = accounts.filter(
    (a) =>
      a.enabled &&
      a.has_cookie &&
      ![
        AccountStatus.Expired,
        AccountStatus.Restricted,
        AccountStatus.Disabled,
        AccountStatus.Error,
      ].includes(a.status),
  );
  const account =
    available.find((a) => a.id === accountID) ||
    available.find((a) => a.is_default) ||
    available[0];
  const inspection = inspectInput(text, CollectionMode.ModeNotes);
  const create = useMutation({
    mutationFn: () => {
      const input = {
        mode: CollectionMode.ModeNotes,
        account_id: account?.id || '',
        text: inspection.canonical,
        config,
      };
      const key = JSON.stringify(input);
      if (request.current.key !== key) request.current = { key, id: crypto.randomUUID() };
      return startCollection({ ...input, request_id: request.current.id });
    },
    onSuccess: (job) => {
      if (job.config.cache_mode === CacheMode.ForceRefresh) {
        try {
          reparseFeedback.begin('job:' + job.id, job.source_count || job.discovered || 1);
          reparseFeedback.accepted('job:' + job.id, [job.id], 0);
        } catch {
          void message.info('重解析已提交，可在解析任务中查看');
        }
      }
      request.current = { key: '', id: '' };
      onCreated(job);
    },
    onError: (e: Error) => void message.error(e.message),
  });
  function changeText(value: string) {
    savedDraft = value;
    setText(value);
  }
  const change = (patch: Partial<CollectionConfig>) => setConfig((old) => ({ ...old, ...patch }));
  return (
    <section className="parse-composer" aria-label="解析输入">
      <Input.TextArea
        aria-label="笔记链接输入"
        value={text}
        onChange={(e) => changeText(e.target.value)}
        autoSize={{ minRows: 3, maxRows: 5 }}
        maxLength={1048576}
        placeholder="粘贴笔记链接、分享文本或笔记ID"
        autoComplete="off"
      />
      {inspection.mismatch || inspection.mixed ? (
        <Alert
          type="warning"
          title={
            <>
              用户主页请在 <Link to="/users">用户空间</Link> 打开
            </>
          }
        />
      ) : inspection.invalid > 0 ? (
        <span className="parse-input-error">{inspection.invalid} 条输入无法识别</span>
      ) : inspection.tooMany ? (
        <span className="parse-input-error">单次最多1000条输入</span>
      ) : text.trim() ? (
        <span className="parse-input-hint">识别到 {inspection.count} 条输入</span>
      ) : null}
      <div className="parse-composer-footer">
        <input
          type="file"
          ref={file}
          hidden
          accept=".txt,text/plain"
          onChange={(e) => {
            const selected = e.target.files?.[0];
            if (!selected) return;
            if (selected.size > 1024 * 1024) {
              void message.error('文本文件不能超过1MiB');
              return;
            }
            void selected
              .arrayBuffer()
              .then((buffer) =>
                changeText(new TextDecoder('utf-8', { fatal: true }).decode(buffer)),
              )
              .catch(() => message.error('无法读取文本文件'));
            e.target.value = '';
          }}
        />
        <Button type="text" icon={<UploadOutlined />} onClick={() => file.current?.click()}>
          导入
        </Button>
        <Select
          aria-label="解析账号"
          value={account?.id}
          onChange={setAccountID}
          placeholder="选择账号"
          options={available.map((a) => ({
            value: a.id,
            label: (a.nickname || a.name) + (a.is_default ? ' · 默认' : ''),
          }))}
        />
        <Button icon={<SlidersOutlined />} onClick={() => setOptionsOpen(true)}>
          解析选项
        </Button>
        <Button
          type="primary"
          icon={<ArrowRightOutlined />}
          loading={create.isPending}
          disabled={
            !account ||
            !text.trim() ||
            !!inspection.invalid ||
            inspection.mismatch ||
            inspection.mixed ||
            inspection.tooMany
          }
          onClick={() => create.mutate()}
        >
          解析
        </Button>
      </div>
      <AppModal
        title="解析选项"
        open={optionsOpen}
        onCancel={() => setOptionsOpen(false)}
        onOk={() => setOptionsOpen(false)}
        okText="完成"
        cancelText="关闭"
        width={640}
      >
        <div className="parse-options-form">
          <label>
            笔记类型
            <Select
              value={config.kind}
              onChange={(kind) => change({ kind })}
              options={[
                { value: NoteKind.KindUnknown, label: '全部' },
                { value: NoteKind.KindImage, label: '图文' },
                { value: NoteKind.KindVideo, label: '视频' },
              ]}
            />
          </label>
          <label>
            标题关键词
            <Input
              value={config.title_keyword}
              maxLength={256}
              onChange={(e) => change({ title_keyword: e.target.value })}
            />
          </label>
          <label>
            发布日期
            <DatePicker.RangePicker
              onChange={(range) =>
                change({
                  published_from_ms: range?.[0]?.startOf('day').valueOf() || 0,
                  published_until_ms: range?.[1]?.endOf('day').valueOf() || 0,
                })
              }
            />
          </label>
          <label>
            实况范围
            <Select
              value={config.live_photo}
              onChange={(live_photo) => change({ live_photo })}
              options={[
                { value: LiveFilter.LiveAny, label: '全部' },
                { value: LiveFilter.LiveOnly, label: '包含实况' },
                { value: LiveFilter.LiveExclude, label: '排除实况' },
              ]}
            />
          </label>
          <Collapse
            ghost
            items={[
              {
                key: 'advanced',
                label: '高级解析选项',
                children: (
                  <Space orientation="vertical" className="parse-options-form">
                    <label>
                      解析并发
                      <InputNumber
                        min={1}
                        max={16}
                        value={config.concurrency}
                        onChange={(v) => change({ concurrency: v || 2 })}
                      />
                    </label>
                    <label>
                      详情缓存
                      <Select
                        value={config.cache_mode}
                        onChange={(cache_mode) => change({ cache_mode })}
                        options={[
                          { value: CacheMode.UseFresh, label: '优先最近缓存' },
                          { value: CacheMode.ForceRefresh, label: '重新获取' },
                          { value: CacheMode.CacheOnly, label: '仅使用缓存' },
                        ]}
                      />
                    </label>
                    <label>
                      账号分配
                      <Select
                        value={config.account_mode}
                        onChange={(account_mode) => change({ account_mode })}
                        options={[
                          { value: AccountMode.AccountFixed, label: '固定账号' },
                          { value: AccountMode.AccountBySource, label: '按来源分配' },
                        ]}
                      />
                    </label>
                    {config.account_mode === AccountMode.AccountBySource && (
                      <Select
                        mode="multiple"
                        aria-label="解析账号池"
                        value={config.account_ids || []}
                        onChange={(account_ids) => change({ account_ids })}
                        options={available.map((a) => ({ value: a.id, label: a.name }))}
                      />
                    )}
                    <label>
                      保留原始响应
                      <Switch
                        checked={config.save_raw}
                        onChange={(save_raw) => change({ save_raw })}
                      />
                    </label>
                  </Space>
                ),
              },
            ]}
          />
        </div>
      </AppModal>
    </section>
  );
}

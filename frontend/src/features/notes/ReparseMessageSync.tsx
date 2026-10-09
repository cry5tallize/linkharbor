import { useEffect, useRef, useState } from 'react';
import { App, Button, Progress } from 'antd';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from 'react-router';
import { getCollection } from '@/features/parsing/api';
import { collectionActive } from '@/features/parsing/labels';
import { reparseFeedback, useReparseFeedback } from '@/shared/reparse-feedback-store';
import { CollectionState } from '@/shared/contracts';

type Entry = ReturnType<typeof reparseFeedback.snapshot>[number];
function ReparseMessage({ entry }: { entry: Entry }) {
  const { message } = App.useApp();
  const client = useQueryClient();
  const navigate = useNavigate();
  const [expired, setExpired] = useState(() => Date.now() >= entry.deadline);
  const settledRef = useRef(false);
  const query = useQuery({
    queryKey: ['reparse-feedback', entry.key, entry.jobs],
    enabled: entry.jobs.length > 0 && !entry.error && !expired,
    queryFn: ({ signal }) => Promise.all(entry.jobs.map((id) => getCollection(id, signal))),
    retry: false,
    gcTime: 0,
    refetchInterval: (q) =>
      !q.state.error && (!q.state.data || q.state.data.some((j) => collectionActive(j.state)))
        ? 2000
        : false,
  });
  useEffect(() => {
    const timer = setTimeout(() => setExpired(true), Math.max(1, entry.deadline - Date.now()));
    return () => clearTimeout(timer);
  }, [entry.deadline]);
  useEffect(() => {
    const jobs = query.data || [];
    const error = entry.error || (query.isError ? '读取重解析进度失败' : '');
    const completed = jobs.reduce((n, j) => n + j.completed, 0);
    const failures =
      entry.rejected + jobs.reduce((n, j) => n + j.failed_items + j.skipped_items, 0);
    const settled =
      !!error ||
      expired ||
      (!!entry.jobs.length &&
        jobs.length === entry.jobs.length &&
        jobs.every((j) => !collectionActive(j.state))) ||
      (!entry.jobs.length && entry.rejected > 0);
    const success =
      settled &&
      !error &&
      !expired &&
      completed >= entry.total &&
      failures === 0 &&
      jobs.every((j) => j.state === CollectionState.Succeeded);
    const label = !settled
      ? '重新解析'
      : success
        ? '重新解析完成'
        : expired
          ? '重解析仍在后台运行'
          : '重解析未全部完成';
    void message.open({
      key: 'reparse:' + entry.key,
      type: error ? 'error' : success ? 'success' : settled ? 'warning' : 'loading',
      duration: settled ? (success ? 3 : 8) : 0,
      content: (
        <div className="reparse-message">
          <div className="reparse-message-heading">
            <strong>{label}</strong>
            <span>
              {completed} / {entry.total}
            </span>
          </div>
          {!settled && (
            <Progress
              percent={Math.min(
                100,
                Math.round(((completed + failures) / Math.max(1, entry.total)) * 100),
              )}
              size="small"
              showInfo={false}
            />
          )}
          <div className="reparse-message-outcome">
            {error ||
              (failures
                ? failures + ' 条未完成，原数据保留'
                : !settled && !entry.jobs.length
                  ? '正在创建任务'
                  : '')}
            {settled && !success && entry.jobs[0] && (
              <Button
                type="link"
                size="small"
                onClick={() => void navigate('/parse?job=' + entry.jobs[0])}
              >
                查看任务
              </Button>
            )}
          </div>
        </div>
      ),
    });
    if (query.data) {
      void client.invalidateQueries({ queryKey: ['notes'] });
      void client.invalidateQueries({ queryKey: ['workspace'] });
    }
    if (settled) {
      settledRef.current = true;
      reparseFeedback.finish(entry.key);
      void client.cancelQueries({ queryKey: ['reparse-feedback', entry.key] });
      void client.invalidateQueries({ queryKey: ['note-detail'] });
      void client.invalidateQueries({ queryKey: ['note-snapshots'] });
    }
  }, [client, entry, expired, message, navigate, query.data, query.isError]);
  useEffect(
    () => () => {
      if (!settledRef.current) message.destroy('reparse:' + entry.key);
      void client.cancelQueries({ queryKey: ['reparse-feedback', entry.key] });
    },
    [client, entry.key, message],
  );
  return null;
}
export function ReparseMessageSync() {
  const { message } = App.useApp();
  const entries = useReparseFeedback();
  const client = useQueryClient();
  useEffect(
    () =>
      reparseFeedback.subscribeErrors((error) => {
        void message.error(error);
      }),
    [message],
  );
  useEffect(
    () => () => {
      reparseFeedback.clear();
      void client.cancelQueries({ queryKey: ['reparse-feedback'] });
      client.removeQueries({ queryKey: ['reparse-feedback'] });
    },
    [client],
  );
  return (
    <>
      {entries.map((entry) => (
        <ReparseMessage key={entry.key} entry={entry} />
      ))}
    </>
  );
}

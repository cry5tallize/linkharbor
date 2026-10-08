import { Alert, Button, Collapse, Skeleton, Space, Tag } from 'antd';
import { useEffect } from 'react';
import {
  DownloadOutlined,
  ExportOutlined,
  ReloadOutlined,
  PauseOutlined,
  CaretRightOutlined,
} from '@ant-design/icons';
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { useNavigate } from 'react-router';
import { CollectionState, CollectionItemState, type CollectionItem } from '@/shared/contracts';
import {
  getCollection,
  getCollectionItems,
  pauseCollection,
  resumeCollection,
  retryCollection,
} from '@/features/parsing/api';
import { collectionActive, collectionStates } from '@/features/parsing/labels';
import { NotePreview } from '@/features/parsing/NotePreview';
import { DownloadPanel } from '@/features/downloads/DownloadPanel';
import type { SearchWork } from './state';

export function SearchWorkContents({
  work,
  preparing,
  error,
  onRetry,
  onDownload,
  downloadDraftKey = 'search-download',
}: {
  work: SearchWork | null;
  preparing: boolean;
  error: string;
  onRetry: () => void;
  onDownload: () => void;
  downloadDraftKey?: string;
}) {
  return (
    <>
      {preparing ? (
        <div className="search-prepare-state">
          <Skeleton active paragraph={{ rows: 4 }} />
          <span role="status">正在创建解析任务…</span>
        </div>
      ) : error ? (
        <Alert
          type="error"
          title="无法创建解析任务"
          description={error}
          action={
            <Button icon={<ReloadOutlined />} onClick={onRetry}>
              重试
            </Button>
          }
        />
      ) : work?.jobID ? (
        <WorkContents
          key={work.jobID}
          work={work}
          onDownload={onDownload}
          downloadDraftKey={downloadDraftKey}
        />
      ) : null}
    </>
  );
}
function WorkContents({
  work,
  onDownload,
  downloadDraftKey,
}: {
  work: SearchWork;
  onDownload: () => void;
  downloadDraftKey: string;
}) {
  const client = useQueryClient();
  const navigate = useNavigate();
  const job = useQuery({
    queryKey: ['collection', work.jobID],
    queryFn: ({ signal }) => getCollection(work.jobID, signal),
    staleTime: 0,
    refetchInterval: (q) => (q.state.data && collectionActive(q.state.data.state) ? 1000 : false),
  });
  const active = !!job.data && collectionActive(job.data.state);
  useEffect(() => {
    if (job.data?.completed) {
      void client.invalidateQueries({ queryKey: ['notes'] });
      void client.invalidateQueries({ queryKey: ['workspace'] });
    }
  }, [client, job.data?.completed]);
  const items = useQuery({
    queryKey: ['search-work-items', work.jobID, job.data?.revision],
    queryFn: ({ signal }) =>
      getCollectionItems(
        {
          job_id: work.jobID,
          limit: 200,
          after_ordinal: 0,
          state: CollectionItemState.ItemUnknown,
        },
        signal,
      ),
    enabled: !!job.data,
    placeholderData: (previous) => previous,
    gcTime: 60000,
  });
  const action = useMutation({
    mutationFn: (kind: 'retry' | 'pause' | 'resume') =>
      ({ retry: retryCollection, pause: pauseCollection, resume: resumeCollection })[kind](
        work.jobID,
      ),
    onSuccess: () => {
      void client.invalidateQueries({ queryKey: ['collection', work.jobID] });
      void client.invalidateQueries({ queryKey: ['search-work-items', work.jobID] });
    },
  });
  if (job.isPending) return <Skeleton active paragraph={{ rows: 5 }} />;
  if (job.isError)
    return (
      <Alert
        type="error"
        title="解析任务加载失败"
        description={job.error.message}
        action={<Button onClick={() => void job.refetch()}>重试</Button>}
      />
    );
  const rows = items.data?.items || [];
  const success = rows.filter(
    (item) =>
      item.snapshot_id &&
      [CollectionItemState.Complete, CollectionItemState.Incomplete].includes(item.state),
  );
  const failed = rows.filter((item) =>
    [
      CollectionItemState.ItemFailed,
      CollectionItemState.ItemCanceled,
      CollectionItemState.ItemInterrupted,
    ].includes(item.state),
  );
  const stable = !active && !items.isFetching && !items.isPlaceholderData && items.isSuccess;
  const hints = {
    images: success.some(
      (item) => item.raw_kind !== 'video' && item.image_count > item.live_photo_count,
    ),
    videos: success.some((item) => item.video_stream_count > 0),
    covers: success.some((item) => item.raw_kind === 'video' && item.image_count > 0),
    live: success.some((item) => item.has_live_photo),
  };
  return (
    <>
      <div className="search-job-summary">
        <Tag color={collectionStates[job.data.state].color}>
          {collectionStates[job.data.state].label}
        </Tag>
        <span>
          {job.data.completed} / {work.noteIDs.length} 条已解析
        </span>
        <Space>
          {active && (
            <Button
              size="small"
              icon={<PauseOutlined />}
              loading={action.isPending}
              onClick={() => action.mutate('pause')}
            >
              暂停
            </Button>
          )}
          {[CollectionState.Paused, CollectionState.Interrupted].includes(job.data.state) && (
            <Button
              size="small"
              icon={<CaretRightOutlined />}
              loading={action.isPending}
              onClick={() => action.mutate('resume')}
            >
              继续解析
            </Button>
          )}
          {[CollectionState.Partial, CollectionState.Failed].includes(job.data.state) && (
            <Button
              size="small"
              icon={<ReloadOutlined />}
              loading={action.isPending}
              onClick={() => action.mutate('retry')}
            >
              重试失败项
            </Button>
          )}
          <Button
            size="small"
            type="text"
            icon={<ExportOutlined />}
            onClick={() => void navigate('/parse?job=' + work.jobID)}
          >
            解析记录
          </Button>
        </Space>
      </div>
      {action.isError && <Alert type="error" title={action.error.message} />}
      {job.data.failure && <Alert type="warning" title={job.data.failure.message} />}
      {items.isError && (
        <Alert
          type="error"
          title="解析结果加载失败"
          description={items.error.message}
          action={<Button onClick={() => void items.refetch()}>重试</Button>}
        />
      )}
      {failed.length > 0 && (
        <Collapse
          size="small"
          className="search-failures"
          items={[
            {
              key: 'failed',
              label: failed.length + ' 条未完成',
              children: failed.map((item) => (
                <p key={item.id}>
                  {item.title || item.note_id}：{item.failure?.message || '未完成解析'}
                </p>
              )),
            },
          ]}
        />
      )}
      {active && (
        <div className="search-prepare-state">
          <Skeleton active paragraph={{ rows: 3 }} />
          <span role="status">正在补全笔记详情 · {job.data.completed} 条已完成</span>
        </div>
      )}
      {work.intent === 'preview' && success[0] && (
        <>
          <NotePreview snapshotID={success[0].snapshot_id} />
          <Button
            className="search-preview-download"
            type="primary"
            icon={<DownloadOutlined />}
            onClick={onDownload}
          >
            下载这条笔记
          </Button>
        </>
      )}
      {work.intent === 'download' && stable && success.length > 0 && (
        <>
          <PreparedNotes items={success} />
          <DownloadPanel
            snapshotIDs={success.map((item) => item.snapshot_id)}
            hints={hints}
            draftKey={downloadDraftKey}
            title={success.length > 1 ? '下载选项 · ' + success.length + ' 条' : '下载选项'}
          />
        </>
      )}
      {stable && success.length === 0 && (
        <Alert type="warning" title="暂无可下载的笔记" description="查看失败原因后重试解析。" />
      )}
    </>
  );
}
function PreparedNotes({ items }: { items: CollectionItem[] }) {
  return items.length > 1 ? (
    <Collapse
      ghost
      size="small"
      items={[
        {
          key: 'notes',
          label: items.length + ' 条可下载笔记',
          children: (
            <ul className="search-prepared-notes">
              {items.map((item) => (
                <li key={item.id}>{item.title || item.note_id}</li>
              ))}
            </ul>
          ),
        },
      ]}
    />
  ) : null;
}

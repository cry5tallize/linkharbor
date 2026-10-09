import { useState } from 'react';
import {
  Alert,
  Button,
  Collapse,
  Descriptions,
  Empty,
  Skeleton,
  Tabs,
  Tag,
  Typography,
} from 'antd';
import { CopyOutlined, ReloadOutlined } from '@ant-design/icons';
import { useQuery, useMutation } from '@tanstack/react-query';
import { reparseNotes } from '@/shared/bridge';
import { getSnapshot, getRawSnapshot } from './api';
import { StreamTable } from './media/StreamTable';
import { ImageCandidates } from './media/ImageCandidates';
import { NotePreview } from '@/features/parsing/NotePreview';
import { formatTime } from './labels';

function Raw({ id }: { id: string }) {
  const query = useQuery({
    queryKey: ['note-raw', id],
    queryFn: ({ signal }) => getRawSnapshot(id, signal),
    gcTime: 0,
  });
  return query.isPending ? (
    <Skeleton />
  ) : query.isError ? (
    <Alert type="error" title={query.error.message} />
  ) : (
    <pre className="json-view">{query.data}</pre>
  );
}
export function NoteContent({ snapshotID }: { snapshotID: string }) {
  const reparse = useMutation({ mutationFn: (id: string) => reparseNotes([id]) });
  const [tab, setTab] = useState('preview');
  const query = useQuery({
    queryKey: ['note-snapshot', snapshotID],
    queryFn: ({ signal }) => getSnapshot(snapshotID, signal),
    staleTime: Infinity,
  });
  if (query.isPending) return <Skeleton active />;
  if (query.isError)
    return (
      <Alert
        type="error"
        title={query.error.message}
        action={<Button onClick={() => void query.refetch()}>重试</Button>}
      />
    );
  const { note, snapshot } = query.data;
  return (
    <Tabs
      tabBarExtraContent={
        <Button
          size="small"
          icon={<ReloadOutlined />}
          loading={reparse.isPending}
          onClick={() => reparse.mutate(note.id)}
        >
          重新解析
        </Button>
      }
      activeKey={tab}
      onChange={setTab}
      destroyOnHidden
      items={[
        {
          key: 'preview',
          label: '内容预览',
          children: <NotePreview snapshotID={snapshotID} embedded />,
        },
        {
          key: 'media',
          label: '媒体候选',
          children: (
            <div className="note-media-sections">
              {note.video && (
                <section>
                  <h3>视频 · {note.video.streams?.length || 0} 个流</h3>
                  <StreamTable streams={note.video.streams || []} />
                </section>
              )}
              {!!note.images?.length && (
                <section>
                  <h3>图片 · {note.images.length} 张</h3>
                  <ImageCandidates images={note.images} />
                </section>
              )}
              {!note.video && !note.images?.length && <Empty description="没有媒体候选" />}
            </div>
          ),
        },
        {
          key: 'info',
          label: '笔记信息',
          children: (
            <>
              <Descriptions
                size="small"
                column={2}
                items={[
                  {
                    key: 'id',
                    label: '笔记ID',
                    children: <Typography.Text copyable>{note.id}</Typography.Text>,
                  },
                  { key: 'kind', label: '类型', children: <Tag>{note.type}</Tag> },
                  { key: 'published', label: '发布时间', children: formatTime(note.created_at_ms) },
                  {
                    key: 'fetched',
                    label: '解析时间',
                    children: formatTime(snapshot.fetched_at_ms),
                  },
                  { key: 'likes', label: '点赞', children: note.interactions.likes ?? '—' },
                  { key: 'saved', label: '收藏', children: note.interactions.collections ?? '—' },
                  { key: 'comments', label: '评论', children: note.interactions.comments ?? '—' },
                  {
                    key: 'account',
                    label: '解析账号',
                    children: snapshot.account_id || '离线导入',
                  },
                ]}
              />
              {!!snapshot.warnings?.length && (
                <Alert type="warning" title="解析警告" description={snapshot.warnings.join('；')} />
              )}
            </>
          ),
        },
        {
          key: 'data',
          label: '解析数据',
          children: (
            <>
              <Button
                icon={<CopyOutlined />}
                onClick={() =>
                  void navigator.clipboard.writeText(JSON.stringify(query.data, null, 2))
                }
              >
                复制数据
              </Button>
              <pre className="json-view">{JSON.stringify(query.data, null, 2)}</pre>
              {snapshot.raw_available && (
                <Collapse
                  items={[{ key: 'raw', label: '原始响应', children: <Raw id={snapshot.id} /> }]}
                />
              )}
            </>
          ),
        },
      ]}
    />
  );
}

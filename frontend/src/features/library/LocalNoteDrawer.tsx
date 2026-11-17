import { Alert, Button, Drawer, Skeleton } from 'antd';
import { useQuery } from '@tanstack/react-query';
import { lazy, Suspense } from 'react';
import type { LibraryWork } from '@/shared/contracts';
import { getDownloadTask } from './api';

const NotePreview = lazy(() =>
  import('@/features/parsing/NotePreview').then((module) => ({ default: module.NotePreview })),
);

/** Read the snapshot that produced the local files, including soft-deleted notes. */
export function LocalNoteDrawer({
  work,
  onClose,
}: {
  work: LibraryWork | null;
  onClose: () => void;
}) {
  const taskID = work?.media?.[0]?.task_id || '';
  const task = useQuery({
    queryKey: ['download-task', taskID],
    queryFn: ({ signal }) => getDownloadTask(taskID, signal),
    enabled: !!work && !!taskID,
    staleTime: 30_000,
    retry: false,
  });
  return (
    <Drawer open={!!work} onClose={onClose} title="笔记内容" size={560} destroyOnHidden>
      {work &&
        (task.isError ? (
          <Alert
            type="error"
            title="笔记内容加载失败"
            description={task.error.message}
            action={<Button onClick={() => void task.refetch()}>重试</Button>}
          />
        ) : task.isPending && taskID ? (
          <Skeleton active />
        ) : task.data?.snapshot_id ? (
          <Suspense fallback={<Skeleton active />}>
            <NotePreview
              key={task.data.snapshot_id}
              snapshotID={task.data.snapshot_id}
              embedded
              contentOnly
            />
          </Suspense>
        ) : (
          <Alert
            type="info"
            title="没有可读取的笔记快照"
            description="已下载的媒体仍可在本地空间查看。"
          />
        ))}
    </Drawer>
  );
}

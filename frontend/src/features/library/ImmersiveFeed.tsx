import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { App, Button, Drawer } from 'antd';
import {
  ArrowDownOutlined,
  ArrowUpOutlined,
  FolderOpenOutlined,
  LeftOutlined,
  RightOutlined,
  FileTextOutlined,
  PlayCircleOutlined,
  MoreOutlined,
} from '@ant-design/icons';
import { LibraryWorkKind, type LibraryWork } from '@/shared/contracts';
import { UserAvatar } from '@/shared/components/UserAvatar';
import { MediaStage } from './MediaStage';
import { downloadMediaURL, openDownloadDirectory, openDownloadFile } from './api';
import { isImageMedia, platformLabel, workCover, workKindLabel } from './labels';
import { rememberFeedNote, rememberFeedPosition, type FeedSession } from './feed-session';
import { mediaSlides, slideMedia } from './media-slides';
import { LivePhotoToggle } from './LivePhotoToggle';
import {
  playbackPreferences,
  hasStoredPlaybackPreferences,
} from '@/shared/components/media/playback-session';

type Props = {
  session: FeedSession;
  works: LibraryWork[];
  total: number;
  hasMore: boolean;
  loading: boolean;
  error?: string;
  onLoadMore: () => void;
  onOpenAuthor: (id: string) => void;
  onOpenNote: (work: LibraryWork) => void;
};

/** A snap-scrolling work stream. Only the visible work mounts a media player. */
export function ImmersiveFeed({
  session,
  works,
  total,
  hasMore,
  loading,
  error,
  onLoadMore,
  onOpenAuthor,
  onOpenNote,
}: Props) {
  const viewport = useRef<HTMLDivElement>(null);
  const [selectedNoteID, setSelectedNoteID] = useState(
    () => session.noteID || works[0]?.note_id || '',
  );
  const [muted, setMuted] = useState(() =>
    hasStoredPlaybackPreferences() ? playbackPreferences().muted : true,
  );
  const active = Math.max(
    0,
    works.findIndex((item) => item.note_id === selectedNoteID),
  );
  const previousWorks = useRef(works);
  const activeIndex = useRef(active);
  useEffect(() => {
    activeIndex.current = active;
    if (works[active]) rememberFeedNote(session, works[active].note_id);
  }, [active, works, session]);
  const work = works[active];
  useLayoutEffect(() => {
    if (previousWorks.current === works) return;
    previousWorks.current = works;
    if (viewport.current) viewport.current.scrollTop = active * viewport.current.clientHeight;
  }, [works, active]);
  useLayoutEffect(() => {
    const element = viewport.current;
    if (element) {
      element.scrollTop = activeIndex.current * element.clientHeight;
      element.focus({ preventScroll: true });
    }
  }, []);
  useEffect(() => {
    if (active >= works.length - 3 && hasMore && !loading && !error) onLoadMore();
  }, [active, works.length, hasMore, loading, error, onLoadMore]);
  useEffect(() => {
    const element = viewport.current;
    if (!element || typeof ResizeObserver !== 'function') return;
    const observer = new ResizeObserver(() => {
      element.scrollTop = activeIndex.current * element.clientHeight;
    });
    observer.observe(element);
    return () => observer.disconnect();
  }, []);

  function go(next: number) {
    if (next < 0 || next >= works.length) return;
    rememberFeedNote(session, works[next].note_id);
    setSelectedNoteID(works[next].note_id);
    viewport.current?.scrollTo({ top: next * viewport.current.clientHeight, behavior: 'instant' });
  }

  return (
    <section
      className="immersive-feed"
      aria-label="沉浸浏览"
      onKeyDown={(event) => {
        if (
          event.defaultPrevented ||
          event.altKey ||
          event.ctrlKey ||
          event.metaKey ||
          (event.target as HTMLElement).closest(
            'input, textarea, select, video, [contenteditable="true"], [role="slider"]',
          )
        )
          return;
        if (event.key === 'ArrowDown' || event.key === 'PageDown') {
          event.preventDefault();
          go(active + 1);
        }
        if (event.key === 'ArrowUp' || event.key === 'PageUp') {
          event.preventDefault();
          go(active - 1);
        }
      }}
    >
      <div
        className="immersive-feed-viewport"
        ref={viewport}
        tabIndex={0}
        aria-label="作品流：上下切换作品，左右切换图片"
        onScroll={(event) => {
          const element = event.currentTarget;
          if (element.clientHeight) {
            const next = works[Math.round(element.scrollTop / element.clientHeight)];
            if (next) setSelectedNoteID(next.note_id);
          }
        }}
      >
        {works.map((item, itemIndex) => (
          <article
            key={item.note_id}
            className="immersive-feed-page"
            aria-hidden={itemIndex !== active}
            inert={itemIndex !== active}
          >
            {itemIndex === active ? (
              <FeedWork
                key={item.note_id}
                work={item}
                session={session}
                muted={muted}
                onMutedChange={setMuted}
                onOpenAuthor={onOpenAuthor}
                onOpenNote={onOpenNote}
              />
            ) : Math.abs(itemIndex - active) === 1 ? (
              <FeedPreview work={item} />
            ) : null}
          </article>
        ))}
      </div>
      <nav className="immersive-feed-navigation" aria-label="切换作品">
        <span className="immersive-feed-position" role="status" aria-live="polite">
          {active + 1} / {total}
        </span>
        <Button
          shape="circle"
          icon={<ArrowUpOutlined />}
          aria-label="上一个作品"
          disabled={active === 0}
          onClick={() => go(active - 1)}
        />
        <Button
          shape="circle"
          icon={<ArrowDownOutlined />}
          aria-label="下一个作品"
          disabled={active >= works.length - 1}
          onClick={() => go(active + 1)}
        />
        <span className="immersive-feed-shortcuts">
          ↑ ↓ 切换作品
          <br />← → 翻图
        </span>
        {loading && <span role="status">正在加载…</span>}
        {error && (
          <div role="alert">
            <span>后续作品加载失败</span>
            <Button size="small" onClick={() => onLoadMore()}>
              重试
            </Button>
          </div>
        )}
        {!loading && hasMore && active >= works.length - 1 && (
          <Button size="small" onClick={() => onLoadMore()}>
            加载更多
          </Button>
        )}
        {!hasMore && active === works.length - 1 && <span>已到最后</span>}
      </nav>
      {!work && <p>没有可浏览的作品</p>}
    </section>
  );
}

function FeedPreview({ work }: { work: LibraryWork }) {
  const cover = workCover(work);
  return (
    <div className="immersive-feed-preview">
      {cover ? (
        <img src={downloadMediaURL(cover.task_id, cover.id, true)} alt="" />
      ) : (
        <PlayCircleOutlined />
      )}
      <span>{work.title || '未命名作品'}</span>
    </div>
  );
}

function FeedWork({
  work,
  session,
  muted,
  onMutedChange,
  onOpenAuthor,
  onOpenNote,
}: {
  work: LibraryWork;
  session: FeedSession;
  muted: boolean;
  onMutedChange: (muted: boolean) => void;
  onOpenAuthor: (id: string) => void;
  onOpenNote: (work: LibraryWork) => void;
}) {
  const { message } = App.useApp();
  const [infoOpen, setInfoOpen] = useState(false);
  const media = work.media || [];
  // A video's cover belongs to the gallery, not the playback sequence.
  const slides = mediaSlides(
    work.kind === LibraryWorkKind.WorkVideo ? media.filter((item) => !isImageMedia(item)) : media,
  );
  const [index, setIndex] = useState(() => {
    const savedID = session.positions.get(work.note_id)?.mediaID;
    return savedID
      ? Math.max(
          0,
          slides.findIndex((item) => item.media.id === savedID || item.motion?.id === savedID),
        )
      : 0;
  });
  const [selectedID, setSelectedID] = useState(
    () => session.positions.get(work.note_id)?.mediaID || '',
  );
  const [resumePoint] = useState(() => session.positions.get(work.note_id));
  const slide = slides[Math.min(index, slides.length - 1)];
  const current = slide
    ? slideMedia(
        slide,
        selectedID === slide.media.id || selectedID === slide.motion?.id
          ? selectedID
          : slide.motion?.id,
      )
    : undefined;
  const selectMedia = (next: number) => {
    if (!slides[next]) return;
    const id = slides[next].motion?.id || slides[next].media.id;
    setSelectedID(id);
    rememberFeedPosition(session, work.note_id, id, 0);
    setIndex(next);
  };
  const cover = workCover(work);
  const title = work.title || '未命名作品';
  const run = async (action: () => Promise<void>) => {
    try {
      await action();
    } catch (error) {
      void message.error((error as Error).message);
    }
  };
  const touch = useRef<{ x: number; y: number } | null>(null);
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      const target = event.target as HTMLElement;
      if (
        event.defaultPrevented ||
        event.altKey ||
        event.ctrlKey ||
        event.metaKey ||
        !target.closest('.immersive-feed') ||
        target.closest(
          '.lh-player, video, input, textarea, select, [contenteditable="true"], [role="slider"]',
        )
      )
        return;
      if (event.key === 'ArrowLeft') {
        event.preventDefault();
        selectMedia(index - 1);
      }
      if (event.key === 'ArrowRight') {
        event.preventDefault();
        selectMedia(index + 1);
      }
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  });
  if (!current)
    return (
      <div className="immersive-feed-unavailable">
        <p>此作品没有可预览的媒体</p>
        <Button onClick={() => onOpenNote(work)}>打开笔记内容</Button>
      </div>
    );
  return (
    <div className="immersive-work">
      <div
        className="immersive-work-stage"
        onTouchStart={(event) => {
          const point = event.touches[0];
          touch.current = { x: point.clientX, y: point.clientY };
        }}
        onTouchEnd={(event) => {
          const start = touch.current;
          touch.current = null;
          if (!start || !isImageMedia(current)) return;
          const point = event.changedTouches[0],
            dx = point.clientX - start.x,
            dy = point.clientY - start.y;
          if (Math.abs(dx) > 48 && Math.abs(dx) > Math.abs(dy))
            selectMedia(index + (dx < 0 ? 1 : -1));
        }}
      >
        <MediaStage
          key={current.id}
          media={current}
          variant="feed"
          initialTime={resumePoint?.mediaID === current.id ? resumePoint.time : 0}
          onProgress={(time) => rememberFeedPosition(session, work.note_id, current.id, time)}
          muted={muted}
          onMutedChange={onMutedChange}
          loop
          onOpenFallback={() => void run(() => openDownloadFile(current.task_id, current.id))}
        />
        <LivePhotoToggle
          slide={slide}
          mediaID={current.id}
          onChange={(id) => {
            setSelectedID(id);
            rememberFeedPosition(session, work.note_id, id, 0);
          }}
        />
        <button
          type="button"
          className="immersive-work-caption"
          onClick={() => onOpenNote(work)}
          aria-label="查看笔记内容"
        >
          <span>@{work.author_name || '未知作者'}</span>
          <h2 title={title}>{title}</h2>
          <span className="immersive-work-caption-action">
            <FileTextOutlined aria-hidden="true" /> 笔记内容
          </span>
        </button>
        <Button
          className="immersive-work-info-trigger"
          shape="circle"
          icon={<MoreOutlined />}
          aria-label="作品文件信息"
          onClick={() => setInfoOpen(true)}
        />
        <span className="immersive-work-badge">
          {workKindLabel(work.kind)}
          {slides.length > 1 ? ` · ${index + 1} / ${slides.length}` : ''}
        </span>
        {slides.length > 1 && (
          <nav className="immersive-work-slides" aria-label="作品媒体翻页">
            <Button
              shape="circle"
              icon={<LeftOutlined />}
              aria-label="上一张图片或媒体"
              disabled={index === 0}
              onClick={() => selectMedia(index - 1)}
            />
            <span>
              {index + 1} / {slides.length}
            </span>
            <Button
              shape="circle"
              icon={<RightOutlined />}
              aria-label="下一张图片或媒体"
              disabled={index === slides.length - 1}
              onClick={() => selectMedia(index + 1)}
            />
          </nav>
        )}
      </div>
      <Drawer open={infoOpen} onClose={() => setInfoOpen(false)} title="作品信息" size={360}>
        <aside className="immersive-work-info" aria-label="当前作品信息">
          <span className="immersive-work-platform">
            {platformLabel(work.platform)} · 本地已保存
          </span>
          <h2 title={title}>{title}</h2>
          <button
            type="button"
            className="immersive-work-author"
            disabled={!work.author_id}
            onClick={() => onOpenAuthor(work.author_id)}
          >
            <UserAvatar url={work.author_avatar} name={work.author_name || '作者'} size={36} />
            <span>{work.author_name || '未知作者'}</span>
          </button>
          <div className="immersive-work-actions">
            <Button
              icon={<FileTextOutlined />}
              onClick={() => {
                setInfoOpen(false);
                onOpenNote(work);
              }}
            >
              笔记详情
            </Button>
            <Button
              icon={<FolderOpenOutlined />}
              onClick={() => void run(() => openDownloadDirectory(current.task_id))}
            >
              打开文件夹
            </Button>
          </div>
          {cover &&
            isImageMedia(current) &&
            slides[index + 1] &&
            isImageMedia(slides[index + 1].media) && (
              <img
                className="immersive-feed-preload"
                src={downloadMediaURL(slides[index + 1].media.task_id, slides[index + 1].media.id)}
                alt=""
                aria-hidden="true"
              />
            )}
        </aside>
      </Drawer>
    </div>
  );
}

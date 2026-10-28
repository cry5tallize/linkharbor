import { useState } from 'react';
import { Platform, type LibraryAuthor } from '@/shared/contracts';
import { platformShortLabels } from '@/shared/contracts/labels';
import { UserAvatar } from '@/shared/components/UserAvatar';
import { downloadMediaURL } from './api';
import { formatBytesValue, formatCount, formatDay } from './labels';

export function AuthorCard({ author, onOpen }: { author: LibraryAuthor; onOpen: () => void }) {
  const [coverFailed, setCoverFailed] = useState(false);
  const cover =
    !coverFailed && author.cover_file_id && author.cover_task_id
      ? downloadMediaURL(author.cover_task_id, author.cover_file_id)
      : '';
  const mediaCount = author.images + author.videos + author.motions;
  return (
    <button
      type="button"
      className="library-author-card"
      aria-label={'打开本地作者空间：' + (author.name || '未知作者')}
      onClick={onOpen}
    >
      <span className="library-author-cover">
        {cover ? (
          <img
            src={cover}
            alt=""
            loading="lazy"
            decoding="async"
            draggable={false}
            onError={() => setCoverFailed(true)}
          />
        ) : (
          <span className="library-author-cover-fallback" aria-hidden="true">
            {Array.from(author.name || '?')[0]}
          </span>
        )}
        <span className="library-author-cover-shade" aria-hidden="true" />
        {author.platform !== Platform.Unknown && (
          <span className="library-author-platform">{platformShortLabels[author.platform]}</span>
        )}
        <span className="library-author-avatar">
          <UserAvatar url={author.avatar_url} name={author.name || '作者'} size={38} />
        </span>
      </span>
      <span className="library-author-body">
        <span className="library-author-name" title={author.name}>
          {author.name || '未知作者'}
        </span>
        <span className="library-author-stats">
          <strong>{formatCount(author.works)}</strong> 个作品 ·{' '}
          <strong>{formatCount(mediaCount)}</strong> 个媒体
        </span>
        <span className="library-author-foot">
          <span>{formatBytesValue(author.bytes)}</span>
          <span>最近 {formatDay(author.last_at_ms)}</span>
        </span>
      </span>
    </button>
  );
}

import { Button, Checkbox } from 'antd';
import { SafeTooltip as Tooltip } from '@/shared/components/SafeTooltip';
import { DownloadOutlined, HeartOutlined, PlayCircleOutlined } from '@ant-design/icons';
import type { SearchCard, Platform } from '@/shared/contracts';
import { NoteCover } from './NoteCover';
import { AuthorLink } from './AuthorLink';

export function NoteSummaryCard({
  item,
  checked,
  disabled,
  selectionDisabled,
  onChoose,
  onPreview,
  onDownload,
  onWarmUp,
  prefix = '搜索',
  accountID = '',
  platform,
}: {
  item: SearchCard;
  checked: boolean;
  disabled: boolean;
  selectionDisabled: boolean;
  onChoose: (checked: boolean) => void;
  onPreview: () => void;
  onDownload: () => void;
  prefix?: string;
  accountID?: string;
  platform?: Platform;
  onWarmUp?: () => void;
}) {
  return (
    <article className={'search-result' + (checked ? ' is-selected' : '')}>
      <div className="search-result-media">
        <button
          type="button"
          className="search-cover-button"
          aria-label={'预览' + prefix + '笔记：' + (item.title || item.id)}
          disabled={disabled}
          onClick={onPreview}
          onPointerEnter={onWarmUp}
          onFocus={onWarmUp}
        >
          <NoteCover src={item.cover_url} title={item.title || '笔记封面'} />
        </button>
        <Checkbox
          className="note-card-checkbox"
          aria-label={'选择' + prefix + '笔记：' + (item.title || item.id)}
          checked={checked}
          disabled={selectionDisabled}
          onChange={(event) => onChoose(event.target.checked)}
        />
        {item.kind === 'video' && (
          <span className="search-video-mark">
            <PlayCircleOutlined />
          </span>
        )}
        <span className="search-kind-mark">
          {item.kind === 'video' ? '视频' : item.kind === 'normal' ? '图文' : '笔记'}
        </span>
      </div>
      <button
        type="button"
        className="workspace-title-button search-result-title"
        disabled={disabled}
        onClick={onPreview}
        title={item.title}
      >
        {item.title || '无标题笔记'}
      </button>
      <AuthorLink
        platform={platform}
        userID={item.author_id}
        name={item.author_name}
        avatarURL={item.author_avatar}
        accountID={accountID}
        className="search-result-author"
      />
      <div className="search-result-footer">
        <span aria-label={'点赞 ' + (item.likes || '未知')}>
          <HeartOutlined />
          {item.likes || '—'}
        </span>
        <Tooltip title="解析并下载">
          <Button
            type="text"
            size="small"
            icon={<DownloadOutlined />}
            disabled={disabled}
            aria-label={'下载' + prefix + '笔记：' + (item.title || item.id)}
            onClick={onDownload}
            onPointerEnter={onWarmUp}
            onFocus={onWarmUp}
          />
        </Tooltip>
      </div>
    </article>
  );
}

import { Link } from 'react-router';
import type { Platform } from '@/shared/contracts';
import { UserAvatar } from './UserAvatar';
import { isUserID, userSpaceTarget } from '@/shared/navigation/user-space-target';

export function AuthorLink({
  userID,
  name,
  avatarURL,
  accountID,
  platform,
  size = 22,
  className = '',
}: {
  userID?: string;
  name?: string;
  avatarURL?: string;
  accountID?: string;
  platform?: Platform;
  size?: number;
  className?: string;
}) {
  const label = name || '未知作者';
  const content = (
    <>
      <UserAvatar url={avatarURL} name={label} size={size} />
      <span title={name}>{label}</span>
    </>
  );
  if (!userID || !isUserID(userID))
    return <span className={'author-link-fallback ' + className}>{content}</span>;
  return (
    <Link
      to={userSpaceTarget(userID, accountID, platform)}
      className={'author-link ' + className}
      aria-label={'查看用户空间：' + label}
      onClick={(event) => event.stopPropagation()}
    >
      {content}
    </Link>
  );
}

import { isPlatformID, authorID, authorProfileURL } from '@/shared/lib/platform';
import { Platform } from '@/shared/contracts';

export function userSpaceTarget(userID: string, accountID?: string, platform?: Platform) {
  const params = new URLSearchParams({
    user: platform === Platform.Douyin ? authorProfileURL(platform, userID) : userID,
  });
  if (accountID) params.set('account', accountID);
  return '/users?' + params.toString();
}

/** Whether the value can address an author on either supported platform. */
export function isUserID(value: string) {
  return isPlatformID(value) || authorID(value) !== '';
}

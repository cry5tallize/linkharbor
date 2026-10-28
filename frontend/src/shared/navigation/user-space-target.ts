import { isPlatformID } from '@/shared/lib/platform';

export function userSpaceTarget(userID: string, accountID?: string) {
  const params = new URLSearchParams({ user: userID });
  if (accountID) params.set('account', accountID);
  return '/users?' + params.toString();
}

/** Whether the value can address an author on either supported platform. */
export function isUserID(value: string) {
  return isPlatformID(value);
}

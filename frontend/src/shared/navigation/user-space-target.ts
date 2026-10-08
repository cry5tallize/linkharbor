export function userSpaceTarget(userID: string, accountID?: string) {
  const params = new URLSearchParams({ user: userID });
  if (accountID) params.set('account', accountID);
  return '/users?' + params.toString();
}

export function isUserID(value: string) {
  return /^[a-f\d]{24}$/i.test(value);
}

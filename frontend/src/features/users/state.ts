import type { SearchWork } from '@/features/search/state';
import { UserListKind } from '@/shared/contracts';

export type ListKind = UserListKind.Posted | UserListKind.Collected;
export type UserRequest = {
  userURL: string;
  accountID: string;
  version: number;
  requestID: string;
  refresh: boolean;
};
export type UserContext = {
  draft: string;
  accountID: string;
  kind: ListKind;
  request: UserRequest | null;
};
export type ListContext = {
  page: number;
  selected: Set<string>;
  localHit: boolean;
  work: SearchWork | null;
};
const users = new Map<string, UserContext>();
const lists = new Map<string, ListContext>();
export const preparedUsers = new Map<string, string>();
export function userContext(key: string, user: string, account: string) {
  if (!users.has(key)) {
    users.set(key, { draft: user, accountID: account, kind: UserListKind.Posted, request: null });
    if (users.size > 8) users.delete(users.keys().next().value!);
  }
  return users.get(key)!;
}
export function listContext(key: string) {
  if (!lists.has(key)) {
    lists.set(key, { page: 1, selected: new Set(), localHit: false, work: null });
    if (lists.size > 8) lists.delete(lists.keys().next().value!);
  }
  return lists.get(key)!;
}
export function resetUserContexts() {
  users.clear();
  lists.clear();
  preparedUsers.clear();
}
export function primeUserEntry(userID: string, input: string) {
  saveUserContext(userID + ':', {
    draft: input,
    accountID: '',
    kind: UserListKind.Posted,
    request: null,
  });
}
export function saveUserContext(key: string, value: UserContext) {
  users.set(key, value);
  if (users.size > 8) users.delete(users.keys().next().value!);
}
export function saveListContext(key: string, value: ListContext) {
  lists.set(key, value);
  if (lists.size > 8) lists.delete(lists.keys().next().value!);
}

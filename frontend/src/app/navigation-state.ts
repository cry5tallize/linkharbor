const searches = new Map<string, string>();

export function rememberPage(path: string, search: string) {
  searches.set(path, search);
  if (searches.size > 64) searches.delete(searches.keys().next().value!);
}
export function pageTarget(path: string) {
  return path + (searches.get(path) || '');
}

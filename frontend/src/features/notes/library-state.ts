import type { NoteSummary } from '@/shared/contracts';
export const libraryState = {
  selecting: false,
  selection: new Map<string, NoteSummary>(),
  pages: new Map<string, number>(),
};
export function rememberLibrary(selecting: boolean, selection: Map<string, NoteSummary>) {
  libraryState.selecting = selecting;
  libraryState.selection = selection;
}
export function rememberLibraryPage(key: string, page: number) {
  libraryState.pages.set(key, page);
  if (libraryState.pages.size > 8)
    libraryState.pages.delete(libraryState.pages.keys().next().value!);
}

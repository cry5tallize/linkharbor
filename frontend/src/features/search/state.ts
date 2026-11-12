import { Platform, type SearchInput, type SearchSelection } from '@/shared/contracts';

export type SearchWork = {
  jobID: string;
  noteIDs: string[];
  intent: 'preview' | 'download';
  title: string;
  request?: SearchSelection;
};
export type SearchDraft = Omit<SearchInput, 'request_id'>;
export const defaultDraft: SearchDraft = {
  account_id: '',
  keyword: '',
  sort: 'general',
  kind: 0,
  time: 0,
  range: 0,
};
// Search context is local to this app run; access references remain in Go.
export const searchWorkspace = {
  platform: Platform.XHS,
  draft: { ...defaultDraft },
  submitted: null as SearchInput | null,
  previousRequest: '',
  page: 1,
  localHit: false,
  localHits: 0,
  credentialVersion: 0,
  selected: new Set<string>(),
  work: null as SearchWork | null,
  prepared: new Map<string, string>(),
  recent: [] as string[],
};

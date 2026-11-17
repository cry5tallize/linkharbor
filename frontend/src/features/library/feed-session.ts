import type { InfiniteData } from '@tanstack/react-query';
import type { LibraryCursor, LibraryPage } from '@/shared/contracts';

export type FeedPosition = { mediaID: string; time: number };
export type FeedSession = {
  seed: number;
  noteID: string;
  positions: Map<string, FeedPosition>;
  data?: InfiniteData<LibraryPage, LibraryCursor>;
};
const sessions = new Map<string, FeedSession>();

export function rememberFeedNote(session: FeedSession, noteID: string) {
  session.noteID = noteID;
}
export function cacheFeedPages(
  session: FeedSession,
  data: InfiniteData<LibraryPage, LibraryCursor>,
) {
  session.data = data;
}
export function rememberFeedPosition(
  session: FeedSession,
  noteID: string,
  mediaID: string,
  time: number,
) {
  session.positions.set(noteID, { mediaID, time });
}

export function feedSession(scope: string): FeedSession {
  const existing = sessions.get(scope);
  if (existing) return existing;
  return newFeedSession(scope);
}

export function newFeedSession(scope: string): FeedSession {
  const seed = (crypto.getRandomValues(new Uint32Array(1))[0] % 1_000_000_000) + 1;
  const session: FeedSession = { seed, noteID: '', positions: new Map() };
  sessions.delete(scope);
  sessions.set(scope, session);
  if (sessions.size > 8) sessions.delete(sessions.keys().next().value!);
  return session;
}

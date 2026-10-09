ALTER TABLE notes ADD COLUMN library_deleted_at_ms INTEGER;
CREATE TABLE note_cover_cache (
 note_id TEXT PRIMARY KEY REFERENCES notes(note_id), snapshot_id TEXT NOT NULL, cached_snapshot_id TEXT NOT NULL DEFAULT '',
 generation INTEGER NOT NULL DEFAULT 1, state INTEGER NOT NULL DEFAULT 1 CHECK(state BETWEEN 0 AND 4),
 suppressed INTEGER NOT NULL DEFAULT 0 CHECK(suppressed IN (0,1)), bytes INTEGER NOT NULL DEFAULT 0,
 cached_at_ms INTEGER NOT NULL DEFAULT 0, error TEXT NOT NULL DEFAULT ''
);
CREATE INDEX cover_pending ON note_cover_cache(state,suppressed);

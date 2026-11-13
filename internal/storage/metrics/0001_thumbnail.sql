CREATE TABLE thumbnail_attempts (
    id TEXT PRIMARY KEY,
    at_ms INTEGER NOT NULL,
    payload TEXT NOT NULL
);
CREATE INDEX thumbnail_attempts_recent ON thumbnail_attempts(at_ms DESC, id DESC);
CREATE TABLE thumbnail_totals (
    id INTEGER PRIMARY KEY CHECK(id = 1),
    last_batch_id TEXT NOT NULL,
    payload TEXT NOT NULL
);

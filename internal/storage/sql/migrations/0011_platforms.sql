-- Every row that belongs to a content platform records which one. Existing
-- rows predate Kuaishou support and are all 小红书, which is what the default
-- backfills; new writes always state the value explicitly.
--
-- The primary keys stay single-column on purpose: a note or author ID is
-- globally unique in practice, and widening the keys would require threading the
-- platform through every query and foreign key. These columns are what the
-- application needs to store, filter and display the platform; the key shapes
-- can change in their own migration if a collision ever appears.

ALTER TABLE accounts ADD COLUMN platform INTEGER NOT NULL DEFAULT 1;
ALTER TABLE authors ADD COLUMN platform INTEGER NOT NULL DEFAULT 1;
ALTER TABLE notes ADD COLUMN platform INTEGER NOT NULL DEFAULT 1;
ALTER TABLE note_snapshots ADD COLUMN platform INTEGER NOT NULL DEFAULT 1;
ALTER TABLE parse_jobs ADD COLUMN platform INTEGER NOT NULL DEFAULT 1;
ALTER TABLE parse_groups ADD COLUMN platform INTEGER NOT NULL DEFAULT 1;
ALTER TABLE parse_sources ADD COLUMN platform INTEGER NOT NULL DEFAULT 1;
ALTER TABLE parse_items ADD COLUMN platform INTEGER NOT NULL DEFAULT 1;
ALTER TABLE download_tasks ADD COLUMN platform INTEGER NOT NULL DEFAULT 1;

-- The login identity is no longer小红书-only.
ALTER TABLE accounts RENAME COLUMN xhs_user_id TO user_id;

-- One default per platform, not one globally: a Kuaishou job must not fall back
-- to a 小红书 account.
DROP INDEX accounts_one_default;
CREATE UNIQUE INDEX accounts_one_default ON accounts (platform)
WHERE is_default = 1 AND deleted_at_ms IS NULL;

-- Listing by platform is the common filter once two platforms exist.
CREATE INDEX notes_platform_recent ON notes(platform, fetched_at_ms DESC, note_id DESC);
CREATE INDEX accounts_platform ON accounts(platform, created_at_ms, id);
CREATE INDEX downloads_platform_recent ON download_tasks(platform, created_at_ms DESC, id DESC);

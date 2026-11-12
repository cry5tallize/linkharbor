-- Tasks created before Douyin integration inherited the table's XHS default.
-- The immutable source snapshot is the authority for task platform identity.
UPDATE download_tasks SET platform=(SELECT platform FROM note_snapshots WHERE id=download_tasks.snapshot_id)
WHERE EXISTS(SELECT 1 FROM note_snapshots WHERE id=download_tasks.snapshot_id AND platform<>download_tasks.platform);

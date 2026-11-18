INSERT INTO note_cover_cache(note_id,snapshot_id)
SELECT note_id,current_snapshot_id FROM notes WHERE library_deleted_at_ms IS NULL AND kind<>2 AND note_id IN (SELECT value FROM json_each(?))
ON CONFLICT(note_id) DO UPDATE SET snapshot_id=excluded.snapshot_id,generation=note_cover_cache.generation+1,state=1,error=''
WHERE note_cover_cache.suppressed=0 AND (note_cover_cache.snapshot_id<>excluded.snapshot_id OR note_cover_cache.state=0);

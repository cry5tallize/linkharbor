INSERT INTO note_cover_cache(note_id,snapshot_id)
SELECT note_id,current_snapshot_id FROM notes WHERE library_deleted_at_ms IS NULL AND kind<>2 AND note_id=?
ON CONFLICT(note_id) DO UPDATE SET snapshot_id=excluded.snapshot_id,generation=note_cover_cache.generation+1,state=1,suppressed=0,error='';

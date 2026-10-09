UPDATE note_cover_cache SET state=4 WHERE note_id=(SELECT c.note_id FROM note_cover_cache c JOIN notes n ON n.note_id=c.note_id WHERE c.state=1 AND c.suppressed=0 AND n.library_deleted_at_ms IS NULL ORDER BY n.fetched_at_ms DESC,c.note_id LIMIT 1)
RETURNING note_id,snapshot_id,generation,state,suppressed,bytes,cached_at_ms,error,cached_snapshot_id;

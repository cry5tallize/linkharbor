UPDATE note_cover_cache SET state=4 WHERE note_id=(
 SELECT c.note_id FROM note_cover_cache c JOIN notes n ON n.note_id=c.note_id
 JOIN note_snapshots s ON s.id=c.snapshot_id
 WHERE c.state=1 AND c.suppressed=0 AND n.library_deleted_at_ms IS NULL
 AND (COALESCE(json_extract(s.pretty_json,'$.type'),'')<>'video' OR EXISTS (
   SELECT 1 FROM download_tasks t JOIN download_files f ON f.task_id=t.id
   WHERE t.note_id=c.note_id AND t.snapshot_id=c.snapshot_id AND f.media_kind=1
 ))
 ORDER BY n.fetched_at_ms DESC,c.note_id LIMIT 1
)
RETURNING note_id,snapshot_id,generation,state,suppressed,bytes,cached_at_ms,error,cached_snapshot_id,(SELECT platform FROM notes WHERE notes.note_id=note_cover_cache.note_id);

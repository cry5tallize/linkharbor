INSERT INTO note_cover_cache(note_id,snapshot_id,state,suppressed)
SELECT note_id,current_snapshot_id,0,1 FROM notes WHERE (?='[]' OR note_id IN (SELECT value FROM json_each(?)))
ON CONFLICT(note_id) DO NOTHING;

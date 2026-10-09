UPDATE notes SET library_deleted_at_ms=COALESCE(library_deleted_at_ms,?),updated_at_ms=? WHERE note_id IN (SELECT value FROM json_each(?));

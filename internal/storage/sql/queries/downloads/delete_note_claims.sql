DELETE FROM note_claims WHERE task_id IN (SELECT value FROM json_each(?));

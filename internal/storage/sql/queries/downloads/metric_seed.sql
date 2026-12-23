SELECT id, state, transferred_bytes, updated_at_ms, revision
FROM download_tasks WHERE state IN (1,2,3,4,5,10)
ORDER BY state, created_at_ms, id LIMIT ?;

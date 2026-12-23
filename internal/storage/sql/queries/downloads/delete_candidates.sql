SELECT id, state FROM download_tasks WHERE id IN (SELECT value FROM json_each(?));

DELETE FROM download_tasks WHERE id IN (SELECT value FROM json_each(?)) AND state IN (6,7,8,9);

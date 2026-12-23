DELETE FROM download_files WHERE task_id IN (SELECT value FROM json_each(?));

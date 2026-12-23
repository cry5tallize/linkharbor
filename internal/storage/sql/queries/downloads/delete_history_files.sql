DELETE FROM download_history_files WHERE task_id IN (SELECT value FROM json_each(?));

DELETE FROM download_history WHERE task_id IN (SELECT value FROM json_each(?));

DELETE FROM download_metrics WHERE task_id IN (SELECT value FROM json_each(?));

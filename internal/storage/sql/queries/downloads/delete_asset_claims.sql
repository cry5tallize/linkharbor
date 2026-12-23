DELETE FROM asset_claims WHERE task_id IN (SELECT value FROM json_each(?));

SELECT COALESCE(SUM(state=6),0),COALESCE(SUM(state=7),0),COALESCE(SUM(state=8),0),COALESCE(SUM(state=9),0)
FROM download_tasks WHERE state IN (6,7,8,9) AND finished_at_ms>=? AND finished_at_ms<?;

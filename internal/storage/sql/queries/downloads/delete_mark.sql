INSERT INTO download_deleted_tasks(task_id,request_id,deleted_at_ms)
SELECT id,request_id,? FROM download_tasks WHERE id=?;

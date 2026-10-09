SELECT EXISTS(SELECT 1 FROM download_deleted_tasks WHERE request_id=?);

DELETE FROM download_attempts WHERE file_id IN (SELECT id FROM download_files WHERE task_id=?);

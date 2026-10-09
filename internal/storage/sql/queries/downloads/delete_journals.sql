DELETE FROM download_finalize_journal WHERE file_id IN (SELECT id FROM download_files WHERE task_id=?);

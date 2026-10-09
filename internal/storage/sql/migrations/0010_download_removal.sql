CREATE TABLE download_deleted_tasks (
 task_id TEXT PRIMARY KEY, request_id TEXT NOT NULL UNIQUE, deleted_at_ms INTEGER NOT NULL
);

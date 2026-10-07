CREATE TABLE download_metrics (
 task_id TEXT PRIMARY KEY REFERENCES download_tasks(id),
 active_millis INTEGER NOT NULL DEFAULT 0 CHECK(active_millis >= 0)
);

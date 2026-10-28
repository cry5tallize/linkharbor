SELECT f.id, f.task_id
FROM download_files AS f
JOIN download_tasks AS t ON t.id=f.task_id
WHERE t.author_user_id=:author
  AND f.state IN (5,6)
  AND COALESCE(json_extract(f.result_json,'$.relative_path'),'')<>''
ORDER BY (f.media_kind=2) DESC, COALESCE(f.completed_at_ms,0) DESC, f.id DESC
LIMIT 1;

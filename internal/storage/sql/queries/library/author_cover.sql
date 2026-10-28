SELECT f.id, f.task_id
FROM download_files AS f
JOIN download_tasks AS t ON t.id=f.task_id
WHERE t.author_user_id=:author
  AND f.state IN (5,6)
  AND f.media_kind=2
  AND COALESCE(json_extract(f.result_json,'$.relative_path'),'')<>''
ORDER BY COALESCE(t.finished_at_ms, t.started_at_ms, t.created_at_ms) DESC,
         f.item_sequence ASC, f.id ASC
LIMIT 1;

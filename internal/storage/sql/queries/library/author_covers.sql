SELECT author_id, file_id, task_id
FROM (
  SELECT t.author_user_id AS author_id, f.id AS file_id, f.task_id AS task_id,
         ROW_NUMBER() OVER (PARTITION BY t.author_user_id ORDER BY (f.media_kind=2) DESC, COALESCE(f.completed_at_ms,0) DESC, f.id DESC) AS place
  FROM download_files AS f
  JOIN download_tasks AS t ON t.id=f.task_id
  WHERE f.state IN (5,6)
    AND COALESCE(json_extract(f.result_json,'$.relative_path'),'')<>''
    AND t.author_user_id IN (SELECT value FROM json_each(:authors))
) AS ranked
WHERE place=1;

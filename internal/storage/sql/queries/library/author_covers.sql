SELECT author_id, file_id, task_id
FROM (
  SELECT t.author_user_id AS author_id, f.id AS file_id, f.task_id AS task_id,
         ROW_NUMBER() OVER (
           PARTITION BY t.author_user_id
           ORDER BY COALESCE(t.finished_at_ms, t.started_at_ms, t.created_at_ms) DESC,
                    f.item_sequence ASC, f.id ASC
         ) AS place
  FROM download_files AS f
  JOIN download_tasks AS t ON t.id=f.task_id
  WHERE f.state IN (5,6)
    AND f.media_kind=2
    AND COALESCE(json_extract(f.result_json,'$.relative_path'),'')<>''
    AND t.author_user_id IN (SELECT value FROM json_each(:authors))
) AS ranked
WHERE place=1;

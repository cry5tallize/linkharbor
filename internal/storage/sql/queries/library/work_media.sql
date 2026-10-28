WITH deduplicated AS (
  SELECT f.id AS id, f.task_id AS task_id, t.note_id AS note_id,
         f.media_kind AS media_kind,
         COALESCE(json_extract(f.result_json,'$.relative_path'),'') AS relative_path,
         COALESCE(json_extract(f.result_json,'$.root'),'') AS root,
         COALESCE(json_extract(f.result_json,'$.bytes'),0) AS bytes,
         json_extract(f.plan_json,'$.representation.width') AS width,
         json_extract(f.plan_json,'$.representation.height') AS height,
         COALESCE(json_extract(f.plan_json,'$.representation.format'),'') AS format,
         COALESCE(json_extract(f.plan_json,'$.representation.codec_group'),'') AS codec_group,
         json_extract(f.plan_json,'$.representation.image_index') AS image_index,
         f.item_sequence AS item_sequence,
         COALESCE(t.finished_at_ms, t.started_at_ms, t.created_at_ms) AS downloaded_at_ms,
         ROW_NUMBER() OVER (
           PARTITION BY t.note_id, COALESCE(json_extract(f.result_json,'$.root'),'') || '|' || COALESCE(json_extract(f.result_json,'$.relative_path'),'')
           ORDER BY COALESCE(t.finished_at_ms, t.started_at_ms, t.created_at_ms) DESC, f.id DESC
         ) AS duplicate
  FROM download_files AS f
  JOIN download_tasks AS t ON t.id=f.task_id
  WHERE f.state IN (5,6)
    AND f.media_kind IN (1,2,3)
    AND COALESCE(json_extract(f.result_json,'$.relative_path'),'')<>''
    AND t.note_id IN (SELECT value FROM json_each(:notes))
)
SELECT note_id, id, task_id, media_kind, relative_path, root, bytes, width, height,
       format, codec_group, image_index, item_sequence, downloaded_at_ms
FROM deduplicated
WHERE duplicate=1
ORDER BY note_id, item_sequence, id;

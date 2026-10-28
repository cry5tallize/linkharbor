SELECT id, task_id, note_id, snapshot_id, title, author_id, author_name, author_avatar, platform,
       media_kind, relative_path, root, bytes, width, height, format, codec_group, image_index,
       cover_url, downloaded_at_ms, completed_at_ms, item_sequence
FROM (
  SELECT projected.*,
         ROW_NUMBER() OVER (PARTITION BY projected.path_key ORDER BY projected.downloaded_at_ms DESC, projected.id DESC) AS duplicate
  FROM (
    SELECT f.id AS id, f.task_id AS task_id, t.note_id AS note_id, t.snapshot_id AS snapshot_id,
           COALESCE(NULLIF(t.title,''), n.title, '') AS title,
           COALESCE(t.author_user_id,'') AS author_id,
           COALESCE(NULLIF(t.author_name,''), a.nickname, '') AS author_name,
           COALESCE(a.avatar_url,'') AS author_avatar, t.platform AS platform, f.media_kind AS media_kind,
           COALESCE(json_extract(f.result_json,'$.relative_path'),'') AS relative_path,
           COALESCE(json_extract(f.result_json,'$.root'),'') AS root,
           COALESCE(json_extract(f.result_json,'$.bytes'),0) AS bytes,
           json_extract(f.plan_json,'$.representation.width') AS width,
           json_extract(f.plan_json,'$.representation.height') AS height,
           COALESCE(json_extract(f.plan_json,'$.representation.format'),'') AS format,
           COALESCE(json_extract(f.plan_json,'$.representation.codec_group'),'') AS codec_group,
           json_extract(f.plan_json,'$.representation.image_index') AS image_index,
           COALESCE(n.cover_url,'') AS cover_url,
           COALESCE(t.finished_at_ms, t.started_at_ms, t.created_at_ms) AS downloaded_at_ms,
           COALESCE(f.completed_at_ms,0) AS completed_at_ms,
           f.item_sequence AS item_sequence,
           COALESCE(json_extract(f.result_json,'$.root'),'') || '|' || COALESCE(json_extract(f.result_json,'$.relative_path'),'') AS path_key,
           CASE :sort
             WHEN 0 THEN -COALESCE(t.finished_at_ms, t.started_at_ms, t.created_at_ms)
             WHEN 1 THEN COALESCE(t.finished_at_ms, t.started_at_ms, t.created_at_ms)
             ELSE -COALESCE(json_extract(f.result_json,'$.bytes'),0)
           END AS rank1,
           f.item_sequence AS rank2
    FROM download_files AS f
    JOIN download_tasks AS t ON t.id=f.task_id
    LEFT JOIN authors AS a ON a.user_id=t.author_user_id
    LEFT JOIN notes AS n ON n.note_id=t.note_id
    WHERE f.state IN (5,6)
      AND COALESCE(json_extract(f.result_json,'$.relative_path'),'')<>''
      AND (:media=0 OR (:media=1 AND f.media_kind=2) OR (:media=2 AND f.media_kind=1) OR (:media=3 AND f.media_kind=3) OR (:media=4 AND f.media_kind>=4))
      AND (:platform=0 OR t.platform=:platform)
      AND (:author='' OR COALESCE(t.author_user_id,'')=:author)
      AND (:search='' OR instr(lower(COALESCE(NULLIF(t.title,''),n.title,'') || ' ' || COALESCE(NULLIF(t.author_name,''),a.nickname,'') || ' ' || COALESCE(json_extract(f.result_json,'$.relative_path'),'')),lower(:search))>0)
  ) AS projected
) AS deduplicated
WHERE duplicate=1
  AND (:has_after=0 OR (rank1, rank2, id) > (:after, :after_seq, :after_id))
ORDER BY rank1, rank2, id
LIMIT :limit;

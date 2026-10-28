SELECT author_id, author_name, author_avatar, platform, files, notes, images, videos, motions,
       documents, bytes, last_at_ms
FROM (
  SELECT author_id,
         COALESCE(NULLIF(MAX(author_name),''), MAX(nickname), '') AS author_name,
         COALESCE(MAX(avatar_url),'') AS author_avatar,
         MAX(platform) AS platform,
         COUNT(*) AS files,
         COUNT(DISTINCT note_id) AS notes,
         COALESCE(SUM(media_kind=2),0) AS images,
         COALESCE(SUM(media_kind=1),0) AS videos,
         COALESCE(SUM(media_kind=3),0) AS motions,
         COALESCE(SUM(media_kind>=4),0) AS documents,
         COALESCE(SUM(COALESCE(json_extract(result_json,'$.bytes'),0)),0) AS bytes,
         MAX(COALESCE(finished_at_ms, started_at_ms, created_at_ms)) AS last_at_ms
  FROM (
    SELECT t.author_user_id AS author_id, t.author_name, t.note_id, t.platform,
           t.finished_at_ms, t.started_at_ms, t.created_at_ms,
           f.id AS file_id, f.media_kind, f.result_json,
           a.nickname, a.avatar_url,
           ROW_NUMBER() OVER (PARTITION BY COALESCE(json_extract(f.result_json,'$.root'),'') || '|' || COALESCE(json_extract(f.result_json,'$.relative_path'),'') ORDER BY COALESCE(t.finished_at_ms, t.started_at_ms, t.created_at_ms) DESC, f.id DESC) AS duplicate
    FROM download_files AS f
    JOIN download_tasks AS t ON t.id=f.task_id
    LEFT JOIN authors AS a ON a.user_id=t.author_user_id
    WHERE t.author_user_id=:author
      AND f.state IN (5,6)
      AND COALESCE(json_extract(f.result_json,'$.relative_path'),'')<>''
  ) AS deduplicated
  WHERE duplicate=1
  GROUP BY author_id
) AS grouped;

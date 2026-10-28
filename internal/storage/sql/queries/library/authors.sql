SELECT author_id, author_name, author_avatar, platform, files, notes, images, videos, motions,
       documents, bytes, last_at_ms, total_count
FROM (
  SELECT author_id,
         COALESCE(NULLIF(MAX(author_nickname),''), '') AS author_name,
         COALESCE(MAX(avatar_url),'') AS author_avatar,
         MAX(platform) AS platform,
         COUNT(*) AS files,
         COUNT(DISTINCT note_id) AS notes,
         COALESCE(SUM(media_kind=2),0) AS images,
         COALESCE(SUM(media_kind=1),0) AS videos,
         COALESCE(SUM(media_kind=3),0) AS motions,
         COALESCE(SUM(media_kind>=4),0) AS documents,
         COALESCE(SUM(bytes),0) AS bytes,
         MAX(downloaded_at_ms) AS last_at_ms,
         CASE :sort WHEN 0 THEN -MAX(downloaded_at_ms) ELSE -COUNT(*) END AS rank1,
         COUNT(*) OVER () AS total_count
  FROM (
    SELECT t.author_user_id AS author_id,
           COALESCE(NULLIF(t.author_name,''), a.nickname, '') AS author_nickname,
           COALESCE(a.avatar_url,'') AS avatar_url,
           t.platform AS platform, t.note_id AS note_id, f.media_kind AS media_kind,
           COALESCE(json_extract(f.result_json,'$.bytes'),0) AS bytes,
           COALESCE(t.finished_at_ms, t.started_at_ms, t.created_at_ms) AS downloaded_at_ms,
           ROW_NUMBER() OVER (PARTITION BY COALESCE(json_extract(f.result_json,'$.root'),'') || '|' || COALESCE(json_extract(f.result_json,'$.relative_path'),'') ORDER BY COALESCE(t.finished_at_ms, t.started_at_ms, t.created_at_ms) DESC, f.id DESC) AS duplicate
    FROM download_files AS f
    JOIN download_tasks AS t ON t.id=f.task_id
    LEFT JOIN authors AS a ON a.user_id=t.author_user_id
    WHERE f.state IN (5,6)
      AND COALESCE(json_extract(f.result_json,'$.relative_path'),'')<>''
      AND COALESCE(t.author_user_id,'')<>''
      AND (:platform=0 OR t.platform=:platform)
  ) AS deduplicated
  WHERE duplicate=1
  GROUP BY author_id
  HAVING :search='' OR instr(lower(COALESCE(NULLIF(MAX(author_nickname),''),'') || ' ' || author_id),lower(:search))>0
) AS grouped
WHERE :has_after=0 OR (rank1, author_id) > (:after, :after_id)
ORDER BY rank1, author_id
LIMIT :limit;

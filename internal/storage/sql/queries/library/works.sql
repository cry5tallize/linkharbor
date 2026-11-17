WITH deduplicated AS (
  SELECT t.note_id AS note_id,
         t.rowid AS shuffle_id,
         COALESCE(NULLIF(t.title,''), n.title, '') AS title,
         COALESCE(t.author_user_id,'') AS author_id,
         COALESCE(NULLIF(t.author_name,''), a.nickname, '') AS author_name,
         COALESCE(a.avatar_url,'') AS author_avatar,
         t.platform AS platform,
         COALESCE(n.cover_url,'') AS cover_url,
         f.media_kind AS media_kind,
         COALESCE(json_extract(f.result_json,'$.bytes'),0) AS bytes,
         COALESCE(t.finished_at_ms, t.started_at_ms, t.created_at_ms) AS downloaded_at_ms,
         ROW_NUMBER() OVER (
           PARTITION BY t.note_id, COALESCE(json_extract(f.result_json,'$.root'),'') || '|' || COALESCE(json_extract(f.result_json,'$.relative_path'),'')
           ORDER BY COALESCE(t.finished_at_ms, t.started_at_ms, t.created_at_ms) DESC, f.id DESC
         ) AS duplicate
  FROM download_files AS f
  JOIN download_tasks AS t ON t.id=f.task_id
  LEFT JOIN authors AS a ON a.user_id=t.author_user_id
  LEFT JOIN notes AS n ON n.note_id=t.note_id
  WHERE f.state IN (5,6)
    AND f.media_kind IN (1,2,3)
    AND COALESCE(json_extract(f.result_json,'$.relative_path'),'')<>''
    AND (:platform=0 OR t.platform=:platform)
    AND (:author='' OR COALESCE(t.author_user_id,'')=:author)
    AND (:search='' OR instr(lower(COALESCE(NULLIF(t.title,''),n.title,'') || ' ' || COALESCE(NULLIF(t.author_name,''),a.nickname,'')),lower(:search))>0)
),
works AS (
  SELECT note_id,
         MAX(title) AS title,
         MAX(author_id) AS author_id,
         MAX(author_name) AS author_name,
         MAX(author_avatar) AS author_avatar,
         MAX(platform) AS platform,
         MAX(cover_url) AS cover_url,
         MAX(downloaded_at_ms) AS downloaded_at_ms,
         COUNT(*) AS media_count,
         COALESCE(SUM(media_kind=2),0) AS image_count,
         COALESCE(SUM(media_kind=1),0) AS video_count,
         COALESCE(SUM(media_kind=3),0) AS motion_count,
         COALESCE(SUM(bytes),0) AS bytes,
         CASE :sort
           WHEN 0 THEN -MAX(downloaded_at_ms)
           WHEN 1 THEN MAX(downloaded_at_ms)
           WHEN 3 THEN ((((MAX(shuffle_id)*1103515245+12345) & 2147483647)*(2*:seed+1)) & 2147483647)
           ELSE -SUM(bytes)
         END AS rank1
  FROM deduplicated
  WHERE duplicate=1
  GROUP BY note_id
  HAVING :media=0
      OR (:media=1 AND SUM(media_kind=1)=0 AND SUM(media_kind=3)=0)
      OR (:media=2 AND SUM(media_kind=1)>0)
      OR (:media=3 AND SUM(media_kind=1)=0 AND SUM(media_kind=3)>0)
)
SELECT note_id, title, author_id, author_name, author_avatar, platform, cover_url,
       downloaded_at_ms, media_count, image_count, video_count, motion_count, bytes, rank1
FROM works
WHERE :has_after=0 OR (rank1, note_id) > (:after, :after_id)
ORDER BY rank1, note_id
LIMIT :limit;

WITH deduplicated AS (
  SELECT t.note_id AS note_id,
         COALESCE(t.author_user_id,'') AS author_id,
         f.media_kind AS media_kind,
         COALESCE(json_extract(f.result_json,'$.bytes'),0) AS bytes,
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
         MAX(author_id) AS author_id,
         SUM(media_kind=1) AS videos,
         SUM(media_kind=3) AS motions,
         SUM(bytes) AS bytes
  FROM deduplicated
  WHERE duplicate=1
  GROUP BY note_id
)
SELECT COUNT(*),
       COALESCE(SUM(videos=0 AND motions=0),0),
       COALESCE(SUM(videos>0),0),
       COALESCE(SUM(videos=0 AND motions>0),0),
       COALESCE(SUM(:media=0 OR (:media=1 AND videos=0 AND motions=0) OR (:media=2 AND videos>0) OR (:media=3 AND videos=0 AND motions>0)),0),
       COALESCE(SUM(CASE WHEN (:media=0 OR (:media=1 AND videos=0 AND motions=0) OR (:media=2 AND videos>0) OR (:media=3 AND videos=0 AND motions>0)) THEN bytes ELSE 0 END),0),
       COUNT(DISTINCT CASE WHEN author_id<>'' AND (:media=0 OR (:media=1 AND videos=0 AND motions=0) OR (:media=2 AND videos>0) OR (:media=3 AND videos=0 AND motions>0)) THEN author_id END)
FROM works;

SELECT COUNT(*),
       COALESCE(SUM(media_kind=2),0),
       COALESCE(SUM(media_kind=1),0),
       COALESCE(SUM(media_kind=3),0),
       COALESCE(SUM(media_kind>=4),0),
       COUNT(DISTINCT CASE WHEN author_id<>'' THEN author_id END),
       COALESCE(SUM(bytes),0),
       COALESCE(SUM(:media=0 OR (:media=1 AND media_kind=2) OR (:media=2 AND media_kind=1) OR (:media=3 AND media_kind=3) OR (:media=4 AND media_kind>=4)),0),
       COALESCE(SUM(CASE WHEN (:media=0 OR (:media=1 AND media_kind=2) OR (:media=2 AND media_kind=1) OR (:media=3 AND media_kind=3) OR (:media=4 AND media_kind>=4)) THEN bytes ELSE 0 END),0),
       COUNT(DISTINCT CASE WHEN author_id<>'' AND (:media=0 OR (:media=1 AND media_kind=2) OR (:media=2 AND media_kind=1) OR (:media=3 AND media_kind=3) OR (:media=4 AND media_kind>=4)) THEN author_id END)
FROM (
  SELECT f.id AS id, f.media_kind AS media_kind, t.author_user_id AS author_id,
         COALESCE(json_extract(f.result_json,'$.bytes'),0) AS bytes,
         ROW_NUMBER() OVER (PARTITION BY COALESCE(json_extract(f.result_json,'$.root'),'') || '|' || COALESCE(json_extract(f.result_json,'$.relative_path'),'') ORDER BY COALESCE(t.finished_at_ms, t.started_at_ms, t.created_at_ms) DESC, f.id DESC) AS duplicate
  FROM download_files AS f
  JOIN download_tasks AS t ON t.id=f.task_id
  LEFT JOIN authors AS a ON a.user_id=t.author_user_id
  LEFT JOIN notes AS n ON n.note_id=t.note_id
  WHERE f.state IN (5,6)
    AND COALESCE(json_extract(f.result_json,'$.relative_path'),'')<>''
    AND (:platform=0 OR t.platform=:platform)
    AND (:author='' OR COALESCE(t.author_user_id,'')=:author)
    AND (:search='' OR instr(lower(COALESCE(NULLIF(t.title,''),n.title,'') || ' ' || COALESCE(NULLIF(t.author_name,''),a.nickname,'') || ' ' || COALESCE(json_extract(f.result_json,'$.relative_path'),'')),lower(:search))>0)
) AS deduplicated
WHERE duplicate=1;

WITH selected AS (SELECT value AS id FROM json_each(?)),
files AS (
 SELECT f.id,f.task_id,f.item_sequence,f.media_kind,f.result_json
 FROM download_files f JOIN selected s ON s.id=f.task_id
 WHERE f.state IN (5,6) AND COALESCE(json_extract(f.result_json,'$.relative_path'),'')<>''
), media AS (
 SELECT *, ROW_NUMBER() OVER (PARTITION BY task_id ORDER BY item_sequence) AS media_position
 FROM files WHERE media_kind IN (1,2,3)
)
SELECT t.id,
 COALESCE(NULLIF(json_extract(n.pretty_json,'$.video.cover_variants[0].url'),''),json_extract(n.pretty_json,'$.images[0].variants[0].url'),''),
 COALESCE(SUM(f.media_kind=2),0), COALESCE(SUM(f.media_kind=1),0),
 COALESCE(SUM(f.media_kind=3),0), COALESCE(SUM(f.media_kind=5),0),
 COALESCE(SUM(f.media_kind IN (4,6,7)),0),
 COALESCE(SUM(json_extract(f.result_json,'$.skip_reason')=1),0),
 COALESCE((SELECT json_group_array(json_object('id',id,'kind',media_kind)) FROM media WHERE task_id=t.id AND media_position<=3),'[]'),
 m.active_millis
FROM selected s JOIN download_tasks t ON t.id=s.id
JOIN note_snapshots n ON n.id=t.snapshot_id
LEFT JOIN files f ON f.task_id=t.id
LEFT JOIN download_metrics m ON m.task_id=t.id
GROUP BY t.id;

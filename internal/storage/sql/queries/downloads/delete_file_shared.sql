WITH targets AS MATERIALIZED (
    SELECT value->>'$.id' AS id, value->>'$.root' AS root,
           lower(value->>'$.relative') AS relative, value->>'$.target' AS target
    FROM json_each(:targets)
), shared AS (
    SELECT DISTINCT p.id
    FROM download_tasks t JOIN download_files f ON f.task_id=t.id
    JOIN targets p ON p.root=t.output_root_key
        AND p.relative=lower(replace(json_extract(f.result_json,'$.relative_path'),'\','/'))
    WHERE NOT (t.id IN (SELECT value FROM json_each(:selected)) AND t.state IN (6,7,8,9))
)
SELECT p.id, s.id IS NOT NULL, c.task_id IS NOT NULL
FROM targets p LEFT JOIN shared s ON s.id=p.id
LEFT JOIN asset_claims c ON c.target_path_key=p.target AND c.task_id<>:task;

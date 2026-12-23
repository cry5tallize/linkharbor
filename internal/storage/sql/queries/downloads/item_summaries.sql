SELECT id, media_kind, asset_key, state,
       COALESCE(plan_json->>'$.relative_path',''), plan_json->>'$.expected_bytes',
       plan_json->>'$.representation.width', plan_json->>'$.representation.height',
       COALESCE(plan_json->>'$.representation.format',''),
       COALESCE(plan_json->>'$.representation.codec_group',''),
       COALESCE(result_json->>'$.relative_path',''), COALESCE(result_json->>'$.bytes',0),
       COALESCE(result_json->>'$.skip_reason',0), error_json->>'$.message'
FROM download_files
WHERE task_id=?
ORDER BY item_sequence;

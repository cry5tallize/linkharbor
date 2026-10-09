SELECT EXISTS(
 SELECT 1 FROM download_files f JOIN download_tasks t ON t.id=f.task_id
 WHERE NOT (t.id IN (SELECT value FROM json_each(:selected)) AND t.state IN (6,7,8,9)) AND t.output_root_key=:root
 AND lower(replace(json_extract(f.result_json,'$.relative_path'),'\','/'))=lower(:relative)
), EXISTS(SELECT 1 FROM asset_claims WHERE target_path_key=:target AND task_id<>:task);

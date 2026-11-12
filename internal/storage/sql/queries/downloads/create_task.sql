INSERT INTO download_tasks(id,request_id,note_id,snapshot_id,title,author_user_id,author_name,account_id,
state,config_json,relative_directory,plan_hash,output_root_key,planned_items,created_at_ms,updated_at_ms,revision,batch_id,live_pairs_json,platform)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?,1,?,?,(SELECT platform FROM note_snapshots WHERE id=?4));

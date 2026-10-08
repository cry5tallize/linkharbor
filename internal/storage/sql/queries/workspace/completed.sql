SELECT t.id,1,t.title,t.note_id,t.snapshot_id,COALESCE(n.cover_url,''),COALESCE(t.author_user_id,''),t.author_name,COALESCE(t.account_id,''),t.finished_at_ms,t.state,0,0,t.planned_items,t.successful_items+t.skipped_items,t.failed_items
FROM download_tasks t LEFT JOIN notes n ON n.note_id=t.note_id WHERE t.state=6
ORDER BY t.finished_at_ms DESC,t.id DESC LIMIT 3;

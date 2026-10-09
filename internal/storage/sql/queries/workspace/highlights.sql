SELECT * FROM (
 SELECT t.id,1 kind,t.title,t.note_id,t.snapshot_id,COALESCE(n.cover_url,''),COALESCE(t.author_user_id,''),t.author_name,COALESCE(t.account_id,''),t.updated_at_ms,t.state,0,0,t.planned_items,t.successful_items+t.skipped_items,t.failed_items
 FROM download_tasks t LEFT JOIN notes n ON n.note_id=t.note_id WHERE t.state IN (1,2,3,4,5,7,8,10)
 UNION ALL
 SELECT g.id,2,'解析作业','','','','','','',g.updated_at_ms,0,g.state,0,
 (SELECT COUNT(*) FROM parse_items i WHERE i.group_id=g.id),
 (SELECT COUNT(*) FROM parse_items i WHERE i.group_id=g.id AND i.state IN (3,6)),
 (SELECT COUNT(*) FROM parse_items i WHERE i.group_id=g.id AND i.state=4)
 FROM parse_groups g WHERE g.state IN (1,2,4,5,6,8)
 UNION ALL
 SELECT p.id,3,'单条解析',p.note_id,COALESCE(p.snapshot_id,''),'','','',p.account_id,p.updated_at_ms,0,0,p.state,1,0,CASE WHEN p.state=4 THEN 1 ELSE 0 END FROM parse_jobs p WHERE p.state IN (1,2,4,6)
) ORDER BY CASE WHEN kind=1 AND state IN (7,8,10) THEN 0 ELSE 1 END,updated_at_ms DESC,id DESC LIMIT 6;

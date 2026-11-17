SELECT COUNT(*), COALESCE(SUM(n.kind=1),0), COALESCE(SUM(n.kind=2),0), COALESCE(SUM(n.has_live_photo=1),0)
FROM notes n LEFT JOIN authors a ON a.user_id=n.author_user_id
WHERE n.library_deleted_at_ms IS NULL AND (:search='' OR instr(lower(n.title || ' ' || COALESCE(a.nickname,'') || ' ' || n.note_id),lower(:search))>0)
AND (:author='' OR n.author_user_id=:author)
  AND (:exclude_downloaded=0 OR NOT EXISTS (SELECT 1 FROM download_tasks AS downloaded WHERE downloaded.note_id=n.note_id AND downloaded.platform=n.platform AND downloaded.state=6));

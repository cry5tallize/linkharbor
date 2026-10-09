SELECT COUNT(*) FROM notes AS n LEFT JOIN authors AS a ON a.user_id=n.author_user_id
WHERE n.library_deleted_at_ms IS NULL AND (:search='' OR instr(lower(n.title || ' ' || COALESCE(a.nickname,'') || ' ' || n.note_id),lower(:search))>0)
  AND (:author='' OR n.author_user_id=:author)
  AND (:kind=0 OR n.kind=:kind)
  AND (:live=0 OR (:live=1 AND n.has_live_photo=1) OR (:live=2 AND n.has_live_photo=0));

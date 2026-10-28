SELECT n.note_id, COALESCE(n.author_user_id,''), COALESCE(a.nickname,''), COALESCE(a.avatar_url,''), COALESCE(s.account_id,''), n.kind, n.raw_kind,
n.title, n.description, n.has_live_photo, n.image_count, n.video_stream_count, n.motion_stream_count,
n.cover_url, n.published_at_ms, n.modified_at_ms, n.fetched_at_ms, n.current_snapshot_id, n.platform
FROM notes AS n LEFT JOIN authors AS a ON a.user_id=n.author_user_id
LEFT JOIN note_snapshots AS s ON s.id=n.current_snapshot_id
WHERE n.library_deleted_at_ms IS NULL AND (:search='' OR instr(lower(n.title || ' ' || COALESCE(a.nickname,'') || ' ' || n.note_id),lower(:search))>0)
  AND (:author='' OR n.author_user_id=:author)
  AND (:kind=0 OR n.kind=:kind)
  AND (:live=0 OR (:live=1 AND n.has_live_photo=1) OR (:live=2 AND n.has_live_photo=0))
  AND (:cursor='' OR (CASE WHEN :sort=1 THEN COALESCE(n.published_at_ms,-1)+2 ELSE n.fetched_at_ms END,n.note_id) < (:at,:cursor))
ORDER BY CASE WHEN :sort=1 THEN COALESCE(n.published_at_ms,-1)+2 ELSE n.fetched_at_ms END DESC, n.note_id DESC LIMIT :limit;

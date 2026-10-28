SELECT n.note_id,COALESCE(n.author_user_id,''),COALESCE(a.nickname,''),COALESCE(a.avatar_url,''),COALESCE(s.account_id,''),n.kind,n.raw_kind,
n.title,n.description,n.has_live_photo,n.image_count,n.video_stream_count,n.motion_stream_count,n.cover_url,n.published_at_ms,n.modified_at_ms,n.fetched_at_ms,n.current_snapshot_id, n.platform
FROM json_each(?) requested JOIN notes n ON n.note_id=requested.value
LEFT JOIN authors a ON a.user_id=n.author_user_id LEFT JOIN note_snapshots s ON s.id=n.current_snapshot_id
WHERE n.library_deleted_at_ms IS NULL ORDER BY CAST(requested.key AS INTEGER);

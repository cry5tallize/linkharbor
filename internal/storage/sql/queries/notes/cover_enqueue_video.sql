INSERT INTO note_cover_cache(note_id,snapshot_id)
SELECT n.note_id,s.id
FROM notes n JOIN note_snapshots s ON s.note_id=n.note_id
WHERE n.note_id=? AND s.id=? AND n.library_deleted_at_ms IS NULL
  AND json_extract(s.pretty_json,'$.type')='video'
  AND EXISTS (
    SELECT 1 FROM json_each(
      CASE WHEN json_array_length(s.pretty_json,'$.video.cover_variants')>0
        THEN json_extract(s.pretty_json,'$.video.cover_variants')
        ELSE json_extract(s.pretty_json,'$.images[0].variants') END
    ) AS v
    WHERE NULLIF(trim(json_extract(v.value,'$.url')),'') IS NOT NULL
       OR json_array_length(v.value,'$.backup_urls')>0
  )
ON CONFLICT(note_id) DO UPDATE SET snapshot_id=excluded.snapshot_id,generation=note_cover_cache.generation+1,state=1,suppressed=0,error=''
WHERE note_cover_cache.snapshot_id<>excluded.snapshot_id OR note_cover_cache.state IN (0,3) OR note_cover_cache.suppressed=1;

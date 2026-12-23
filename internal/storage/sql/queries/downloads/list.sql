SELECT t.id, t.note_id, t.snapshot_id, t.title, COALESCE(t.author_user_id,''), t.author_name, COALESCE(t.account_id,''), t.state, t.config_json, t.relative_directory, t.plan_hash, t.planned_items, t.successful_items, t.skipped_items, t.failed_items, t.fulfilled_items, t.completed_bytes, t.transferred_bytes, t.current_item_id, t.current_sequence, t.current_bytes, t.current_total, t.error_json, t.created_at_ms, t.started_at_ms, t.finished_at_ms, t.updated_at_ms, t.revision, COALESCE(t.batch_id,''), t.live_pairs_json, t.platform
FROM download_tasks AS t
WHERE (:at=0 OR (t.created_at_ms, t.id)<(:at,:cursor))
  AND (:state=0 OR t.state=:state)
  AND (:state<>0 OR :group=0 OR (:group=1 AND t.state IN (1,2,3,4,5,7,8,10)) OR (:group=2 AND t.state IN (1,2,3,5)) OR (:group=3 AND t.state=4) OR (:group=4 AND t.state IN (7,8,10)) OR (:group=5 AND t.state IN (1,2,3,4,5,10)) OR (:group=6 AND t.state IN (6,7,8,9)) OR (:group=7 AND t.state IN (2,3)) OR (:group=8 AND t.state IN (1,5)) OR (:group=9 AND t.state IN (6,9)))
  AND (:note='' OR t.note_id=:note)
  AND (:author='' OR t.author_user_id=:author)
  AND (:search='' OR instr(lower(t.title || ' ' || t.author_name || ' ' || t.note_id),lower(:search))>0)
  AND (:since=0 OR COALESCE(t.finished_at_ms,t.started_at_ms,t.created_at_ms)>=:since)
  AND (:until=0 OR COALESCE(t.finished_at_ms,t.started_at_ms,t.created_at_ms)<:until)
  AND (:batch='' OR t.batch_id=:batch)
ORDER BY
  CASE WHEN :sort='smart' THEN CASE t.state
    WHEN 3 THEN 1 WHEN 2 THEN 2 WHEN 5 THEN 3 WHEN 1 THEN 4
    WHEN 7 THEN 5 WHEN 8 THEN 5 WHEN 10 THEN 5 WHEN 4 THEN 6 ELSE 7 END END,
  CASE WHEN :sort='smart' AND t.state IN (2,3) THEN COALESCE(t.started_at_ms,t.created_at_ms) END,
  CASE WHEN :sort='smart' AND t.state IN (4,7,8,10) THEN t.updated_at_ms END DESC,
  CASE WHEN :sort='smart' AND t.state IN (6,9) THEN COALESCE(t.finished_at_ms,t.updated_at_ms) END DESC,
  CASE WHEN :sort='oldest' OR (:sort='smart' AND t.state IN (1,5)) THEN t.created_at_ms END,
  CASE WHEN :sort='oldest' OR (:sort='smart' AND t.state IN (1,5)) THEN t.id END,
  t.created_at_ms DESC, t.id DESC
LIMIT :limit OFFSET :offset;

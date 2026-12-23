SELECT t.id
FROM download_tasks AS t
WHERE ((:action=1 AND t.state IN (1,2,3,5))
    OR (:action=2 AND t.state IN (4,10))
    OR (:action=3 AND t.state IN (7,8))
    OR (:action=4 AND t.state IN (6,9)))
  AND (:state=0 OR t.state=:state)
  AND (:state<>0 OR :group=0 OR (:group=1 AND t.state IN (1,2,3,4,5,7,8,10)) OR (:group=2 AND t.state IN (1,2,3,5)) OR (:group=3 AND t.state=4) OR (:group=4 AND t.state IN (7,8,10)) OR (:group=5 AND t.state IN (1,2,3,4,5,10)) OR (:group=6 AND t.state IN (6,7,8,9)) OR (:group=7 AND t.state IN (2,3)) OR (:group=8 AND t.state IN (1,5)) OR (:group=9 AND t.state IN (6,9)))
  AND (:note='' OR t.note_id=:note)
  AND (:author='' OR t.author_user_id=:author)
  AND (:search='' OR instr(lower(t.title || ' ' || t.author_name || ' ' || t.note_id),lower(:search))>0)
  AND (:since=0 OR COALESCE(t.finished_at_ms,t.started_at_ms,t.created_at_ms)>=:since)
  AND (:until=0 OR COALESCE(t.finished_at_ms,t.started_at_ms,t.created_at_ms)<:until)
  AND (:batch='' OR t.batch_id=:batch)
ORDER BY t.created_at_ms DESC, t.id DESC;

SELECT t.state, COUNT(*)
FROM download_tasks t
WHERE (:history=0 OR EXISTS(SELECT 1 FROM download_history h WHERE h.task_id=t.id))
AND (:note='' OR t.note_id=:note) AND (:author='' OR t.author_user_id=:author)
AND (:search='' OR instr(lower(t.title || ' ' || t.author_name || ' ' || t.note_id),lower(:search))>0)
AND (:since=0 OR COALESCE(t.finished_at_ms,t.started_at_ms,t.created_at_ms)>=:since)
AND (:until=0 OR COALESCE(t.finished_at_ms,t.started_at_ms,t.created_at_ms)<:until)
AND (:batch='' OR t.batch_id=:batch)
GROUP BY t.state;

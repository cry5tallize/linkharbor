SELECT COALESCE(SUM(t.state IN (2,3)),0), COALESCE(SUM(t.state IN (1,5)),0), COALESCE(SUM(t.state IN (6,9)),0),
COUNT(*),COALESCE(SUM(t.state IN (1,2,3,4,5,7,8,10)),0),COALESCE(SUM(t.state IN (1,2,3,5)),0),COALESCE(SUM(t.state=4),0),COALESCE(SUM(t.state IN (7,8,10)),0),COALESCE(SUM(t.state IN (1,2,3,4,5,10)),0),COALESCE(SUM(t.state IN (6,7,8,9)),0),
COALESCE(SUM((:state=0 OR t.state=:state) AND (:state<>0 OR :group=0 OR (:group=1 AND t.state IN (1,2,3,4,5,7,8,10)) OR (:group=2 AND t.state IN (1,2,3,5)) OR (:group=3 AND t.state=4) OR (:group=4 AND t.state IN (7,8,10)) OR (:group=5 AND t.state IN (1,2,3,4,5,10)) OR (:group=6 AND t.state IN (6,7,8,9)) OR (:group=7 AND t.state IN (2,3)) OR (:group=8 AND t.state IN (1,5)) OR (:group=9 AND t.state IN (6,9)))),0)
FROM download_tasks t
WHERE (:history=0 OR EXISTS(SELECT 1 FROM download_history h WHERE h.task_id=t.id))
AND (:note='' OR t.note_id=:note) AND (:author='' OR t.author_user_id=:author)
AND (:search='' OR instr(lower(t.title || ' ' || t.author_name || ' ' || t.note_id),lower(:search))>0)
AND (:since=0 OR COALESCE(t.finished_at_ms,t.started_at_ms,t.created_at_ms)>=:since)
AND (:until=0 OR COALESCE(t.finished_at_ms,t.started_at_ms,t.created_at_ms)<:until)
AND (:batch='' OR t.batch_id=:batch);

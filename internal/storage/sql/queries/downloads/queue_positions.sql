-- Match next.sql before restricting results to the visible page.
WITH queued AS (
    SELECT t.id, t.created_at_ms,
           NOT EXISTS (SELECT 1 FROM note_claims c WHERE c.note_id=t.note_id) AS ready
    FROM download_tasks t
    WHERE t.state=1 AND (t.created_at_ms,t.id) <= (?,?)
), ranked AS (
    SELECT id, CASE WHEN ready THEN SUM(ready) OVER (ORDER BY created_at_ms, id)
                    ELSE -1 END AS position
    FROM queued
)
SELECT id, position FROM ranked WHERE id IN (SELECT value FROM json_each(?));

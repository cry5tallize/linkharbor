FROM download_tasks AS t
WHERE t.state IN (1,2,3,4,5,10)
ORDER BY t.created_at_ms, t.id
;

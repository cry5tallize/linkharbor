AND t.state IN (0,6,9)
ORDER BY CASE WHEN t.state IN (6,9) THEN COALESCE(t.finished_at_ms,t.updated_at_ms) END DESC,
         t.created_at_ms DESC, t.id DESC LIMIT :limit OFFSET :offset;

AND t.state=:bucket
ORDER BY COALESCE(t.started_at_ms,t.created_at_ms), t.created_at_ms DESC, t.id DESC
LIMIT :limit OFFSET :offset;

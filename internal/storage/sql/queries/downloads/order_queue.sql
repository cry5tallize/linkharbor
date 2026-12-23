AND t.state=:bucket
ORDER BY t.created_at_ms, t.id LIMIT :limit OFFSET :offset;

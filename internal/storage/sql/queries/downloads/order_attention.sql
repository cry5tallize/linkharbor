AND t.state IN (7,8,10)
ORDER BY t.updated_at_ms DESC, t.created_at_ms DESC, t.id DESC LIMIT :limit OFFSET :offset;

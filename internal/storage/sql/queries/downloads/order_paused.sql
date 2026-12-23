AND t.state=4
ORDER BY t.updated_at_ms DESC, t.created_at_ms DESC, t.id DESC LIMIT :limit OFFSET :offset;

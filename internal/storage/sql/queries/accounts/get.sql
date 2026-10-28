SELECT id, name, user_id, nickname, avatar_url, status, enabled, is_default,
       length(secret_blob) > 0, credential_version, validated_at_ms,
       last_error, created_at_ms, updated_at_ms, platform
FROM accounts WHERE id = ? AND deleted_at_ms IS NULL;

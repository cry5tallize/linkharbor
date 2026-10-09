SELECT group_id,note_id,account_id,credential_version,ref_blob,secret_provider FROM parse_items WHERE note_id=? AND ref_priority>0 ORDER BY ordinal DESC LIMIT 1;

INSERT INTO app_settings(key,schema_version,value_json,revision,updated_at_ms) VALUES('parse_download_defaults',2,?,1,?)
ON CONFLICT(key) DO UPDATE SET value_json=excluded.value_json,revision=app_settings.revision+1,updated_at_ms=excluded.updated_at_ms;

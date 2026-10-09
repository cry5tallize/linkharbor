UPDATE note_cover_cache SET generation=generation+1,state=0,suppressed=1,bytes=0,cached_at_ms=0,error='' WHERE (?='[]' OR note_id IN (SELECT value FROM json_each(?))) RETURNING note_id;

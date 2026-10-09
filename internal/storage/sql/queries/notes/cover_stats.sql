SELECT COALESCE(SUM(bytes>0),0),COALESCE(SUM(bytes),0),COALESCE(SUM(state=3),0) FROM note_cover_cache WHERE suppressed=0;

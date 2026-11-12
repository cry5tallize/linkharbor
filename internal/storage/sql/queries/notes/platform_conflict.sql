SELECT EXISTS(SELECT 1 FROM notes WHERE note_id=? AND platform<>?)
    OR EXISTS(SELECT 1 FROM authors WHERE user_id=? AND platform<>?);

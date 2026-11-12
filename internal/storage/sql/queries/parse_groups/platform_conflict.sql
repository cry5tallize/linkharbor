SELECT EXISTS(SELECT 1 FROM parse_items WHERE group_id=? AND note_id=? AND platform<>?);

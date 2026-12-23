SELECT t.id, t.state, t.planned_items, t.successful_items, t.skipped_items,
       t.failed_items, t.fulfilled_items, t.completed_bytes, t.transferred_bytes,
       t.current_item_id, t.current_sequence, t.current_bytes, t.current_total,
       t.error_json, t.started_at_ms, t.finished_at_ms, t.updated_at_ms, t.revision

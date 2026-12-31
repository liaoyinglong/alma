package threadshttp

// This predicate is deliberately conservative. An empty active path or the
// string "New Chat" alone cannot prove that every persisted message is absent.
// Unknown metadata, changed timestamps, links and explicit customization
// stay visible. This is opt-in client behavior, also on a shared Full server.
const blankChatSQL = `SELECT t.id FROM chat_threads t
WHERE t.title = 'New Chat'
  AND t.updated_at = t.created_at
  AND COALESCE(t.is_generating, 0) = 0
  AND COALESCE(t.is_favorited, 0) = 0
  AND COALESCE(t.is_favorite_pinned, 0) = 0
  AND t.favorite_pinned_order IS NULL AND t.sidebar_pin_slot IS NULL
  AND COALESCE(t.is_incognito, 0) = 0 AND COALESCE(t.enable_artifacts, 0) = 0
  AND t.prompt_app_id IS NULL AND t.artifact_workspace_id IS NULL AND t.parent_thread_id IS NULL
  AND t.tools IS NULL AND t.skill_ids IS NULL AND t.tools_compact_view IS NULL
  AND NOT EXISTS (SELECT 1 FROM chat_messages m WHERE m.thread_id = t.id)
  AND t.id NOT IN (SELECT c.parent_thread_id FROM chat_threads c WHERE c.parent_thread_id IS NOT NULL)
  AND t.id NOT IN (SELECT c.thread_id FROM channel_mappings c WHERE c.thread_id IS NOT NULL)
  AND CASE WHEN t.metadata IS NULL THEN 1 WHEN NOT json_valid(t.metadata) THEN 0
    ELSE json_type(t.metadata) = 'object'
      AND NOT EXISTS (SELECT 1 FROM json_each(t.metadata) j WHERE NOT (
        (j.key = '_activePathRebuilt' AND j.type IN ('true', 'false'))
        OR (j.key = 'activePath' AND j.type = 'array' AND json_array_length(t.metadata, '$.activePath') = 0)
        OR (j.key = 'savedTails' AND j.type = 'object' AND NOT EXISTS (SELECT 1 FROM json_each(t.metadata, '$.savedTails')))
        OR (j.key = 'chronology' AND j.type = 'object' AND NOT EXISTS (
          SELECT 1 FROM json_each(t.metadata, '$.chronology') k WHERE NOT (
            (k.key IN ('firstUserMessageAt', 'lastUserMessageAt') AND k.type = 'null')
            OR (k.key = 'coverage' AND k.type = 'text' AND k.value = 'active-path')
          )
        ))
      )) END`

func blankChatIDs(tx dbtx, id string) (map[string]bool, error) {
	q := blankChatSQL
	var args []any
	if id != "" {
		q += " AND t.id = ?"
		args = append(args, id)
	}
	rows, err := tx.Query(q, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

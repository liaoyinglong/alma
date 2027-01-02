// Package dejahistory transfers visible, completed, local native chat turns.
package dejahistory

import (
	"context"
	"database/sql"
	"errors"
	"strings"
	"time"

	"github.com/yetone/alma/server-go/internal/turns"
)

// Usage receipts are inserted AFTER the assistant reply is committed, not
// when a reply starts streaming. A slow turn therefore cannot be overtaken
// by a newer completed turn. Older sessions with no per-turn provider proof
// are deliberately not reconstructed from the thread's mutable model.
func highWater(ctx context.Context, db *sql.DB) (int64, error) {
	var n int64
	if db == nil {
		return 0, errors.New("history database unavailable")
	}
	err := db.QueryRowContext(ctx, "SELECT coalesce(max(rowid),0) FROM usage_records").Scan(&n)
	return n, err
}

const receiptsPage = `
 SELECT rowid AS n,message_id,thread_id,provider_id,1 candidate FROM usage_records
 WHERE rowid>? AND rowid<=? ORDER BY rowid LIMIT ?
`

const visibleProjection = `), native AS (
 SELECT u.n,t.id thread,coalesce(w.path,'alma/no-project') project,m.id assistant,a.id human
 FROM page u
 JOIN providers p ON p.id=u.provider_id
 JOIN chat_threads t ON t.id=u.thread_id
 LEFT JOIN workspaces w ON w.id=coalesce(t.workspace_id,t.artifact_workspace_id)
 JOIN chat_messages m ON m.id=u.message_id AND m.thread_id=t.id
 JOIN chat_messages a ON a.id=m.parent_id AND a.thread_id=t.id
 WHERE p.type IN ('openai','anthropic','google','aihubmix','openrouter','deepseek','copilot','azure','moonshot','custom','claude-subscription','zai-coding-plan','kimi-coding-plan','opencode-go','cloudflare-ai-gateway','ollama','volcengine')
 AND NOT EXISTS (SELECT 1 FROM agent_op_traces tr WHERE tr.id='op_'||m.id
   AND (tr.thread_id<>t.id OR tr.message_id<>m.id OR tr.surface<>'chat' OR tr.status<>'completed'
        OR tr.provider_id<>u.provider_id))
 AND t.is_incognito=0 AND (t.parent_thread_id IS NULL OR
   (json_extract(t.metadata,'$.branchOf')=t.parent_thread_id AND EXISTS
    (SELECT 1 FROM chat_threads parent WHERE parent.id=t.parent_thread_id AND parent.is_incognito=0)))
 AND ((t.workspace_id IS NULL AND t.artifact_workspace_id IS NULL) OR (w.id IS NOT NULL AND w.remote_host_id IS NULL AND w.is_temporary=0 AND coalesce(w.archived_at,'')='' AND trim(w.path)<>''))
 AND m.parent_tool_call_id IS NULL AND a.parent_tool_call_id IS NULL
 AND t.title NOT LIKE '⏰ Cron:%'
 AND NOT EXISTS(SELECT 1 FROM channel_mappings cm WHERE cm.thread_id=t.id)
 AND json_valid(t.metadata) AND json_type(t.metadata)='object'
 AND NOT EXISTS(SELECT 1 FROM json_each(t.metadata) WHERE key IN ('botLane','botRoom','sideChat','side','teamChannel','teamShared','botChat','leadParentId','isCron','personalRun','personalAgent','herdrSession','isSubagent','private') AND value IS NOT NULL AND value<>0 AND value<>'')
 AND (json_type(t.metadata,'$.activePath') IS NULL OR (
   EXISTS(SELECT 1 FROM json_each(t.metadata,'$.activePath') WHERE value=m.id)
   AND EXISTS(SELECT 1 FROM json_each(t.metadata,'$.activePath') WHERE value=a.id)))
 AND json_valid(a.metadata) AND json_valid(m.metadata)
 AND NOT EXISTS(SELECT 1 FROM json_each(a.metadata) WHERE key IN ('isCompactionIndicator','automated','hidden','isHidden','synthetic','private','personalRunId','personalNudge','personalApprovalId','webhook','personalDuplicateOf') AND value IS NOT NULL AND value<>0 AND value<>'')
 AND NOT EXISTS(SELECT 1 FROM json_each(m.metadata) WHERE key IN ('isCompactionIndicator','automated','hidden','isHidden','synthetic','private','personalRunId','personalNudge','personalApprovalId','webhook','personalDuplicateOf','aborted','error') AND value IS NOT NULL AND value<>0 AND value<>'')
 AND coalesce(json_extract(a.metadata,'$.source'),'') NOT IN ('cron','heartbeat','system','loop','goal','background-resume','auto','dispatch','routed')
 AND json_valid(a.message) AND json_extract(a.message,'$.role')='user'
 AND json_valid(m.message) AND json_extract(m.message,'$.role')='assistant'
), parts AS (
 SELECT n.n,n.thread,n.project,CASE WHEN x.id=n.human THEN 0 ELSE 1 END slot,x.timestamp,
   p.key idx, json_extract(p.value,'$.text') body
 FROM native n JOIN chat_messages x ON x.id IN(n.human,n.assistant)
 JOIN json_each(x.message,'$.parts') p
 WHERE p.type='object' AND json_extract(p.value,'$.type')='text'
 AND json_type(p.value,'$.text')='text'
 AND NOT coalesce(json_extract(p.value,'$.hidden'),0)
 AND NOT coalesce(json_extract(p.value,'$.synthetic'),0)
 AND coalesce(json_extract(p.value,'$.state'),'done')='done'
)
SELECT page.n,page.candidate,parts.thread,parts.project,parts.slot,parts.timestamp,parts.body
FROM page LEFT JOIN parts ON parts.n=page.n ORDER BY page.n,parts.slot,parts.idx`

// readPage returns a bounded page of completion receipts, preserving a receipt
// even if it produced no eligible text. No attachment, tool I/O, prompt or
// reasoning field is selected by this query.
func readPage(ctx context.Context, db *sql.DB, after, through int64, limit int) ([]Record, int64, bool, int, error) {
	return projectPage(ctx, db, receiptsPage, after, through, limit)
}

// A manual scan uses persisted assistant message order. It can accept a
// completed chat trace even when a provider didn't return token usage, but
// never a running trace. This is intentionally NOT the incremental cursor:
// an older assistant placeholder can finish long after a newer one.
// Window BEFORE checking eligibility: even a million non-chat rows are
// processed in bounded slices. Only assistant candidates count as skipped.
const historyPage = `SELECT m.rowid n,m.id message_id,m.thread_id,
 CASE WHEN json_valid(m.message) THEN coalesce(json_extract(m.message,'$.role')='assistant',0) ELSE 0 END candidate,
 coalesce((SELECT ur.provider_id FROM usage_records ur WHERE ur.message_id=m.id AND ur.thread_id=m.thread_id
    ORDER BY ur.rowid DESC LIMIT 1),
   (SELECT tr.provider_id FROM agent_op_traces tr WHERE tr.id='op_'||m.id AND tr.message_id=m.id AND tr.thread_id=m.thread_id
    AND tr.surface='chat' AND tr.status='completed' AND tr.ended_at IS NOT NULL)) provider_id
 FROM chat_messages m WHERE m.rowid>? AND m.rowid<=? ORDER BY m.rowid LIMIT ?`

func highHistoryWater(ctx context.Context, db *sql.DB) (int64, error) {
	if db == nil {
		return 0, errors.New("history database unavailable")
	}
	var n int64
	err := db.QueryRowContext(ctx, "SELECT coalesce(max(rowid),0) FROM chat_messages").Scan(&n)
	return n, err
}
func readHistoryPage(ctx context.Context, db *sql.DB, after, through int64, limit int) ([]Record, int64, bool, int, error) {
	return projectPage(ctx, db, historyPage, after, through, limit)
}
func projectPage(ctx context.Context, db *sql.DB, page string, after, through int64, limit int) ([]Record, int64, bool, int, error) {
	if db == nil || limit < 1 || limit > 1024 {
		return nil, after, false, 0, errors.New("invalid history page")
	}
	return runProjection(ctx, db, page, after, through, limit, after, through, limit)
}

// readFinishedPair is only for a successful persisted native runner turn
// whose selected provider and exact assistant row were supplied by that
// runner, not by a client or recovered from the current thread model.
func readFinishedPair(ctx context.Context, db *sql.DB, threadID, messageID, providerID string) ([]Record, error) {
	if db == nil {
		return nil, errors.New("history database unavailable")
	}
	if threadID == "" || messageID == "" || providerID == "" {
		return nil, nil
	}
	const page = `SELECT 1 n,?1 thread_id,?2 message_id,?3 provider_id,1 candidate
 WHERE NOT EXISTS(SELECT 1 FROM usage_records u WHERE u.message_id=?2 AND
 (u.thread_id<>?1 OR u.provider_id IS NULL OR u.provider_id<>?3))`
	r, _, _, _, err := runProjection(ctx, db, page, 0, 1, 1, threadID, messageID, providerID)
	return r, err
}

func runProjection(ctx context.Context, db *sql.DB, page string, after, through int64, limit int, args ...any) ([]Record, int64, bool, int, error) {
	rows, err := db.QueryContext(ctx, "WITH page AS MATERIALIZED ("+page+visibleProjection, args...)
	if err != nil {
		return nil, after, false, 0, err
	}
	defer rows.Close()
	next := after
	count, candidates := 0, 0
	var records []Record
	var pair [2]Record
	var content [2]strings.Builder
	blocked := false
	flush := func() {
		if !blocked && content[0].Len() > 0 && content[1].Len() > 0 {
			pair[0].Text = content[0].String()
			pair[1].Text = content[1].String()
			records = append(records, pair[0], pair[1])
		}
		pair = [2]Record{}
		content = [2]strings.Builder{}
		blocked = false
	}
	for rows.Next() {
		var id int64
		var candidate int
		var thread, project, stamp, body sql.NullString
		var slot sql.NullInt64
		if err := rows.Scan(&id, &candidate, &thread, &project, &slot, &stamp, &body); err != nil {
			return nil, after, false, 0, err
		}
		if id != next {
			flush()
			next = id
			count++
			candidates += candidate
		}
		if blocked || !slot.Valid || !body.Valid {
			continue
		}
		builder := &content[slot.Int64]
		if len(body.String)+builder.Len() > 1024*1024 {
			blocked = true
			continue
		}
		s := strings.TrimSpace(body.String)
		if strings.HasPrefix(s, "[System Event -") || strings.Contains(strings.ToLower(s), "{{alma-secret:") || strings.HasPrefix(s, "data:") {
			blocked = true
			continue
		}
		if s == "" {
			continue
		}
		// Do not send mask-reference IDs or an unmaskable credential to a separate
		// index. A changed string is omitted rather than persisting Alma's references.
		if masked, ok := turns.RedactSecretText(s); !ok || masked != s {
			blocked = true
			continue
		}
		ts, err := time.Parse(time.RFC3339Nano, stamp.String)
		if err != nil {
			blocked = true
			continue
		}
		r := &pair[slot.Int64]
		if builder.Len() > 0 {
			builder.WriteByte('\n')
		}
		r.Harness = "alma"
		r.SessionID = thread.String
		r.Project = project.String
		r.Role = []string{"user", "assistant"}[slot.Int64]
		r.Time = ts.UTC()
		builder.WriteString(s)
	}
	if err := rows.Err(); err != nil {
		return nil, after, false, 0, err
	}
	flush()
	return records, next, count < limit || next >= through, candidates - len(records)/2, nil
}

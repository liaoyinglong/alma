package threadshttp

import (
	"fmt"
	"testing"

	"github.com/yetone/alma/server-go/internal/jsonx"
	"github.com/yetone/alma/server-go/internal/routetest"
)

func TestBlankChatOptIn(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("ALMA_LITE", mode)
			db, reg, log := setup(t)
			exec(t, db, `INSERT INTO workspaces (id,name,project_config) VALUES ('repo','Repo','{"defaultModel":"p:m","defaultReasoningEffort":"high","defaultFastMode":true}'), ('worktree','Worktree',NULL)`)
			thread(t, db, "blank", "New Chat", `{}`)
			thread(t, db, "emptyRead", "New Chat", `{"activePath":[],"_activePathRebuilt":true,"savedTails":{},"chronology":{"firstUserMessageAt":null,"lastUserMessageAt":null,"coverage":"active-path"}}`)
			for id, meta := range map[string]string{"message": `{"activePath":[]}`, "archived": `{"archivedAt":"2026-01-01"}`, "bad": `{"chronology":"not-json"}`, "custom": `{"projectNote":"keep"}`, "pin": `{}`, "busy": `{}`, "changed": `{}`, "linked": `{}`, "parent": `{}`, "child": `{}`, "renamed": `{}`} {
				thread(t, db, id, "New Chat", meta)
			}
			exec(t, db, `UPDATE chat_threads SET sidebar_pin_slot=1 WHERE id='pin'`)
			exec(t, db, `UPDATE chat_threads SET is_generating=1 WHERE id='busy'`)
			exec(t, db, `UPDATE chat_threads SET updated_at='changed' WHERE id='changed'`)
			exec(t, db, `UPDATE chat_threads SET title='Renamed' WHERE id='renamed'`)
			exec(t, db, `UPDATE chat_threads SET parent_thread_id='parent' WHERE id='child'`)
			exec(t, db, `INSERT INTO channel_mappings (id,thread_id) VALUES ('c','linked')`)
			message(t, db, "m", "message", "", ts, ts)
			// New Chat + all messages absent, not just active path.
			ids, err := blankChatIDs(db, "")
			if err != nil || len(ids) != 2 || !ids["blank"] || !ids["emptyRead"] {
				t.Fatalf("eligible=%v err=%v", ids, err)
			}
			normal := routetest.Want(t, reg, "GET", "/api/threads?fields=list", "", 200).([]any)
			for _, r := range normal {
				if r.(*jsonx.Object).Val("blankChat") != nil {
					t.Fatal("ordinary clients exposed opt-in hint")
				}
			}
			opt := routetest.Want(t, reg, "GET", "/api/threads?fields=list&blankChatEligibility=1", "", 200).([]any)
			var n int
			for _, r := range opt {
				if r.(*jsonx.Object).Val("blankChat") == true {
					n++
				}
			}
			if n != 2 {
				t.Fatalf("hint count %d", n)
			}
			create := func(workspace, candidate string, status int) *jsonx.Object {
				return routetest.Obj(t, reg, "POST", "/api/threads", fmt.Sprintf(`{"title":"New Chat","workspaceId":%q,"blankChatEligibility":true,"reuseBlankThreadId":%q}`, workspace, candidate), status)
			}
			a := create("repo", "", 201)
			id := a.Val("id").(string)
			if a.Val("blankChat") != true || a.Val("reasoningEffort") != "high" || a.Val("fastMode") != true || a.Val("model") != "p:m" || a.Val("createdAt") != a.Val("updatedAt") {
				t.Fatalf("created=%s", jsonx.Marshal(a))
			}
			// A GET detail may stamp path migration metadata even before
			// the user speaks. That must not make a previously empty
			// chat permanently fail eligibility.
			exec(t, db, `UPDATE chat_threads SET metadata = '{"activePath":[],"_activePathRebuilt":true,"chronology":{"firstUserMessageAt":null,"lastUserMessageAt":null,"coverage":"active-path"}}' WHERE id = ?`, id)
			lenBefore := len(*log)
			b := create("repo", id, 200)
			if b.Val("id") != id || len(*log) != lenBefore {
				t.Fatalf("reused=%s broadcasts=%v", jsonx.Marshal(b), *log)
			}
			c := create("worktree", id, 201)
			if c.Val("id") == id || c.Val("workspaceId") != "worktree" {
				t.Fatalf("cross worktree reused: %s", jsonx.Marshal(c))
			}
			message(t, db, "newmsg", id, "", ts, ts)
			d := create("repo", id, 201)
			if d.Val("id") == id {
				t.Fatal("stale candidate reused after send")
			}
			// Without opt-in, POST always makes a new row.
			e := routetest.Obj(t, reg, "POST", "/api/threads", fmt.Sprintf(`{"title":"New Chat","workspaceId":"repo","reuseBlankThreadId":%q}`, d.Val("id")), 201)
			if e.Val("id") == d.Val("id") || e.Val("blankChat") != nil {
				t.Fatal("legacy behavior changed")
			}
			var count int
			if err := db.QueryRow("SELECT COUNT(*) FROM chat_threads WHERE id = ?", id).Scan(&count); err != nil || count != 1 {
				t.Fatalf("original row lost %d %v", count, err)
			}
		})
	}
}

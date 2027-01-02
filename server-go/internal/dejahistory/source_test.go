package dejahistory

import (
	"context"
	"database/sql"
	"github.com/yetone/alma/server-go/internal/routetest"
	"github.com/yetone/alma/server-go/internal/schema"
	"github.com/yetone/alma/server-go/internal/store"
	"path/filepath"
	"testing"
)

// All data in these tests is synthetic; never open the user's Alma database.
func fixtureSource(t *testing.T) *sql.DB {
	t.Helper()
	return routetest.DB(t, `
 CREATE TABLE usage_records(message_id TEXT,thread_id TEXT,provider_id TEXT);
 CREATE TABLE providers(id TEXT PRIMARY KEY,type TEXT);
 CREATE TABLE chat_threads(id TEXT PRIMARY KEY,title TEXT,is_incognito INTEGER,parent_thread_id TEXT,workspace_id TEXT,metadata TEXT,model TEXT,artifact_workspace_id TEXT);
 CREATE TABLE workspaces(id TEXT PRIMARY KEY,path TEXT,remote_host_id TEXT,archived_at TEXT,is_temporary INTEGER DEFAULT 0);
 CREATE TABLE chat_messages(id TEXT PRIMARY KEY,thread_id TEXT,parent_id TEXT,parent_tool_call_id TEXT,timestamp TEXT,message TEXT,metadata TEXT);
 CREATE TABLE channel_mappings(thread_id TEXT);
 CREATE TABLE agent_op_traces(id TEXT PRIMARY KEY,message_id TEXT,thread_id TEXT,provider_id TEXT,surface TEXT,status TEXT,ended_at TEXT);
 INSERT INTO providers VALUES ('native','openai'),('ext','acp');
 INSERT INTO workspaces VALUES ('w','/fixture/main-other',NULL,NULL,0);
 INSERT INTO chat_threads VALUES ('t','regular',0,NULL,'w','{"activePath":["u","a","b"]}','ext:latest',NULL);
 INSERT INTO chat_messages VALUES
 ('u','t',NULL,NULL,'2026-12-01T01:00:00Z','{"role":"user","parts":[{"type":"text","text":"first"},{"type":"file","url":"data:image/png;base64,NO"},{"type":"text","text":"second"}]}','{}'),
 ('a','t','u',NULL,'2026-12-01T01:00:01Z','{"role":"assistant","parts":[{"type":"reasoning","text":"NEVER"},{"type":"text","text":"yes"},{"type":"tool-read","output":"NEVER"}]}','{}'),
 ('b','t','u',NULL,'2026-12-01T01:00:02Z','{"role":"assistant","parts":[{"type":"text","text":"external"}]}','{}');
 INSERT INTO usage_records VALUES ('a','t','native'),('b','t','ext');
 `)
}
func TestSourceCompletionCursorAndVisibleParts(t *testing.T) {
	db := fixtureSource(t)
	ctx := context.Background()
	hi, err := highWater(ctx, db)
	if err != nil || hi != 2 {
		t.Fatalf("water=%d err=%v", hi, err)
	}
	r, n, done, skip, err := readPage(ctx, db, 0, hi, 1)
	if err != nil || len(r) != 2 || n != 1 || done || skip != 0 {
		t.Fatalf("page: %#v %d %v %d %v", r, n, done, skip, err)
	}
	if r[0].Project != "/fixture/main-other" || r[0].Role != "user" || r[0].Text != "first\nsecond" || r[1].Text != "yes" || r[1].Harness != "alma" || r[1].SessionID != "t" {
		t.Fatalf("projection %#v", r)
	}
	r, n, done, skip, err = readPage(ctx, db, n, hi, 1)
	if err != nil || len(r) != 0 || n != 2 || !done || skip != 1 {
		t.Fatalf("ACP page: %#v %d %v %d %v", r, n, done, skip, err)
	}
	// The thread's latest model is external, but an earlier-started native
	// reply can finish AFTER its neighbour (not in message-row order).
	if _, err = db.Exec("INSERT INTO usage_records VALUES ('a','t','native')"); err != nil {
		t.Fatal(err)
	}
	hi, _ = highWater(ctx, db)
	r, n, done, skip, err = readPage(ctx, db, n, hi, 2)
	if err != nil || len(r) != 2 || n != 3 || !done || skip != 0 {
		t.Fatal(n, done, skip, err)
	}
}
func TestSourceExclusions(t *testing.T) {
	for name, query := range map[string]string{
		"temporary workspace":        "UPDATE workspaces SET is_temporary=1",
		"personal run":               `UPDATE chat_threads SET metadata='{"personalRun":{"id":"private"}}'`,
		"traced error":               "INSERT INTO agent_op_traces VALUES ('op_a','a','t','native','chat','failed','done')",
		"trace and receipt disagree": "INSERT INTO agent_op_traces VALUES ('op_a','a','t','ext','chat','completed','done')",
		"incognito":                  "UPDATE chat_threads SET is_incognito=1",
		"archived":                   "UPDATE workspaces SET archived_at='2026-12-01'",
		"remote":                     "UPDATE workspaces SET remote_host_id='r'",
		"room":                       `UPDATE chat_threads SET metadata='{"botRoom":{"members":[]}}'`,
		"inactive branch":            `UPDATE chat_threads SET metadata='{"activePath":["u","b"]}'`,
		"subagent":                   "UPDATE chat_messages SET parent_tool_call_id='sub' WHERE id='a'",
		"private subthread":          "UPDATE chat_threads SET parent_thread_id='agent'",
		"external channel":           "INSERT INTO channel_mappings VALUES ('t')",
		"automated user":             `UPDATE chat_messages SET metadata='{"source":"heartbeat"}' WHERE id='u'`,
		"missing receipt":            "DELETE FROM usage_records WHERE provider_id='native'",
		"unverified provider":        "UPDATE usage_records SET provider_id='missing'",
		"secret ref":                 `UPDATE chat_messages SET message='{"role":"user","parts":[{"type":"text","text":"{{alma-secret:fixture}}"}]}' WHERE id='u'`,
		"authorization":              `UPDATE chat_messages SET message='{"role":"user","parts":[{"type":"text","text":"Authorization: Bearer fictional-credential-for-test-only"}]}' WHERE id='u'`,
	} {
		t.Run(name, func(t *testing.T) {
			db := fixtureSource(t)
			if _, err := db.Exec(query); err != nil {
				t.Fatal(err)
			}
			r, _, done, _, err := readPage(context.Background(), db, 0, 2, 4)
			if err != nil || !done || len(r) != 0 {
				t.Fatalf("expected no text, got %#v (%v)", r, err)
			}
		})
	}
}

func TestSourceUnassignedIsNotMissingOrRemote(t *testing.T) {
	db := fixtureSource(t)
	for _, tc := range []struct {
		id   string
		want bool
	}{{"NULL", true}, {"'unresolved'", false}} {
		if _, err := db.Exec("UPDATE chat_threads SET workspace_id=" + tc.id); err != nil {
			t.Fatal(err)
		}
		r, _, _, _, err := readPage(context.Background(), db, 0, 2, 10)
		if err != nil {
			t.Fatal(err)
		}
		if tc.want {
			if len(r) != 2 || r[0].Project != "alma/no-project" {
				t.Fatalf("unassigned: %#v", r)
			}
		} else if len(r) != 0 {
			t.Fatal("unresolved path was treated as unassigned")
		}
	}
}

func TestSourceCurrentMigratedDatabase(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), store.DBFile)
	if _, err := schema.Migrate(ctx, path); err != nil {
		t.Fatal(err)
	}
	db, err := store.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	const ts = "2026-12-01T01:00:00Z"
	for _, q := range []string{
		"INSERT INTO providers(id,name,type,api_key,models,created_at,updated_at) VALUES ('native','synthetic','openai','','[]',?1,?1)",
		"INSERT INTO chat_threads(id,title,created_at,updated_at) VALUES ('t','synthetic',?1,?1)",
		`INSERT INTO chat_messages(id,thread_id,message,timestamp,created_at,updated_at) VALUES ('u','t','{"role":"user","parts":[{"type":"text","text":"hello"}]}',?1,?1,?1)`,
		`INSERT INTO chat_messages(id,thread_id,parent_id,message,timestamp,created_at,updated_at) VALUES ('a','t','u','{"role":"assistant","parts":[{"type":"text","text":"hi"}]}',?1,?1,?1)`,
		"INSERT INTO usage_records(id,message_id,thread_id,provider_id,date,timestamp,created_at) VALUES ('usage_a','a','t','native','2026-12-01',?1,?1)",
	} {
		if _, err := db.Exec(q, ts); err != nil {
			t.Fatal(err)
		}
	}
	hi, err := highWater(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	r, _, done, _, err := readPage(ctx, db, 0, hi, 5)
	if err != nil || !done || len(r) != 2 || r[1].Text != "hi" {
		t.Fatalf("migrated fixture: %#v %v", r, err)
	}
}

func TestSourceBackfillTraceWithoutUsage(t *testing.T) {
	for _, test := range []struct {
		state, provider, surface string
		want                     bool
	}{{"completed", "native", "chat", true}, {"running", "native", "chat", false}, {"completed", "ext", "chat", false}, {"completed", "native", "subagent", false}} {
		t.Run(test.state+test.provider+test.surface, func(t *testing.T) {
			ctx := context.Background()
			db := fixtureSource(t)
			if _, err := db.Exec("DELETE FROM usage_records"); err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec("INSERT INTO agent_op_traces VALUES ('op_a','a','t',?,?,?,'2026-12-01T01:00:01Z')", test.provider, test.surface, test.state); err != nil {
				t.Fatal(err)
			}
			hi, err := highHistoryWater(ctx, db)
			if err != nil {
				t.Fatal(err)
			}
			r, _, _, _, err := readHistoryPage(ctx, db, 0, hi, 4)
			if err != nil || ((len(r) == 2) != test.want) {
				t.Fatalf("historical projection length=%d err=%v", len(r), err)
			}
			if w, err := highWater(ctx, db); err != nil || w != 0 {
				t.Fatalf("incremental watermark came from an in-place trace: %d %v", w, err)
			}
		})
	}
}

func TestSourceRecognizesExplicitLocalForkNotAHiddenChild(t *testing.T) {
	db := fixtureSource(t)
	if _, err := db.Exec(`INSERT INTO chat_threads(id,title,is_incognito,metadata) VALUES('parent','fixture',0,'{}');
 UPDATE chat_threads SET parent_thread_id='parent',metadata='{"branchOf":"parent","activePath":["u","a"]}' WHERE id='t'`); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	read := func() int {
		t.Helper()
		r, _, _, _, err := readPage(ctx, db, 0, 2, 4)
		if err != nil {
			t.Fatal(err)
		}
		return len(r)
	}
	if n := read(); n != 2 {
		t.Fatalf("ordinary fork got %d records", n)
	}
	if _, err := db.Exec("UPDATE chat_threads SET is_incognito=1 WHERE id='parent'"); err != nil {
		t.Fatal(err)
	}
	if n := read(); n != 0 {
		t.Fatalf("fork of incognito parent got %d", n)
	}
}

func TestSourceConfirmedFinishedNativeWithoutUsage(t *testing.T) {
	db := fixtureSource(t)
	ctx := context.Background()
	if _, err := db.Exec("DELETE FROM usage_records WHERE message_id='a'"); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		thread, msg, provider string
		count                 int
	}{{"t", "a", "native", 2}, {"other", "a", "native", 0}, {"t", "a", "absent", 0}, {"t", "a", "ext", 0}, {"t", "b", "native", 0}, {"t", "bad", "native", 0}} {
		r, err := readFinishedPair(ctx, db, c.thread, c.msg, c.provider)
		if err != nil || len(r) != c.count {
			t.Fatalf("%v got %d: %v", c, len(r), err)
		}
	}
}

func TestSourceMalformedRowDoesNotBlockOtherHistory(t *testing.T) {
	ctx := context.Background()
	db := fixtureSource(t)
	if _, err := db.Exec(`INSERT INTO chat_threads(id,title,is_incognito,parent_thread_id,metadata) VALUES('broken','fixture',0,'parent','{');
 INSERT INTO chat_messages(id,thread_id,parent_id,message,metadata,timestamp) VALUES('broken-a','broken','u','{','{','bad');
 INSERT INTO usage_records VALUES ('broken-a','broken','native');
 UPDATE chat_messages SET metadata='{' WHERE id='b';
 `); err != nil {
		t.Fatal(err)
	}
	hi, err := highHistoryWater(ctx, db)
	if err != nil {
		t.Fatal(err)
	}
	records, _, done, _, err := readHistoryPage(ctx, db, 0, hi, 20)
	if err != nil || !done || len(records) != 2 || records[1].Text != "yes" {
		t.Fatalf("eligible turn beside malformed rows: %#v err=%v", records, err)
	}
}

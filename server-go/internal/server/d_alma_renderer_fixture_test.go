package server

// Test-only cross-process backend used to capture native D-Alma UI against
// actual Go API, versioned health and one migrated, synthetic SQLite DB.
// No model, MCP process, credentials, paired phone, or external Relay.
import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/yetone/alma/server-go/internal/nodechild"
	"github.com/yetone/alma/server-go/internal/schema"
	"github.com/yetone/alma/server-go/internal/store"
)

func TestDAlmaRendererFixture(t *testing.T) {
	manifest := os.Getenv("D_ALMA_TEST_FIXTURE_MANIFEST")
	if manifest == "" {
		t.Skip("explicit renderer fixture only")
	}
	// The data directory is ALWAYS created by this test and never from env.
	t.Setenv("ALMA_LITE", "1")
	// Prevent even background account/model-catalog network access.
	t.Setenv("ALMA_TEST_AUTH_BASE", "http://127.0.0.1:9")
	t.Setenv("ALMA_TEST_MODELS_DEV", "")
	dir := t.TempDir()
	t.Setenv("ALMA_DATA_DIR", dir)
	t.Setenv("ALMA_USER_DATA_DIR", dir)
	if _, err := schema.Migrate(context.Background(), filepath.Join(dir, store.DBFile)); err != nil {
		t.Fatal(err)
	}
	// Hold the existing Go-only lazy backend in its idle state. Optional
	// app probes (plugins/crew/etc.) may request Node, but this screenshot
	// fixture deliberately cannot start one. Without parking those requests
	// the real local hub changes ownership to the nonexistent Node and a
	// second client can race the first client's optional probes. No core API,
	// socket message, or history is mocked.
	var s *Server
	child := nodechild.Config{Lazy: true, Node: filepath.Join(dir, "fixture-node-unavailable"), Script: filepath.Join(dir, "fixture-node-unavailable.mjs"),
		OnWake: func(reason string) {
			if s != nil {
				s.Child.Park("renderer fixture: Node intentionally unavailable")
			}
		},
	}
	s = New(Config{DataDir: dir, Daemon: true, DAlmaShared: true, BuildVersion: "fixture-version", Child: child})
	s.Threads.LocalHub = func() bool { return true }
	s.Bridge.Idle = func() bool { return true }
	// The supervisor never runs in this fixture. A cancelled Run marks it
	// stopped and resolves outstanding bridge waits before server close.
	stopNode := func() {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_ = s.Child.Run(ctx)
	}
	s.openDB()
	if s.DB() == nil {
		t.Fatal("no fixture DB")
	}
	defer s.DB().Close()
	s.markStartupDone(true)
	// A local-only inert fixture model lets the real composer show its usual
	// selectable model. The test never sends a prompt or contacts a provider.
	if _, err := s.DB().Exec(`INSERT INTO providers(id,name,type,api_key,base_url,enabled,models,available_models,created_at,updated_at) VALUES ('fixture','Fixture provider','custom','synthetic-not-a-secret','http://127.0.0.1:9/v1',1,'[{"id":"fixture-model","name":"Fixture model"}]','[]','c','u')`); err != nil {
		t.Fatal(err)
	}
	// Bound all HTTP requests from optional Node-only routes. No real Node
	// process is available here, and a cancelled HTTP request should not
	// keep the isolated backend alive at shutdown.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		s.ServeHTTP(w, r.WithContext(ctx))
	}))
	defer srv.Close()
	defer stopNode()
	call := func(method, path string, body any, out any, want int) {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		r, err := http.NewRequest(method, srv.URL+path, bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		r.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		if resp.StatusCode != want {
			t.Fatalf("%s %s: %d", method, path, resp.StatusCode)
		}
		if err = json.NewDecoder(resp.Body).Decode(out); err != nil {
			t.Fatal(err)
		}
	}
	var h map[string]any
	call("GET", "/api/health", nil, &h, 200)
	var settings map[string]any
	call("PUT", "/api/settings", map[string]any{"chat": map[string]any{"defaultModel": "fixture:fixture-model"}, "onboarding": map[string]any{"dismissed": true, "permissionsDismissed": true}}, &settings, 200)
	projectPath := filepath.Join(dir, "shared-project")
	if err := os.Mkdir(projectPath, 0700); err != nil {
		t.Fatal(err)
	}
	var project struct{ ID, Name string }
	call("POST", "/api/workspaces", map[string]any{"path": projectPath, "name": "Shared project"}, &project, 201)
	var chat, other struct{ ID, Title string }
	call("POST", "/api/threads", map[string]any{"title": "Shared chat history", "workspaceId": project.ID, "model": "fixture:fixture-model"}, &chat, 201)
	call("POST", "/api/threads", map[string]any{"title": "Second project conversation", "workspaceId": project.ID, "model": "fixture:fixture-model"}, &other, 201)
	// Seed an already-saved chat history in the isolated DB. No Agent/model is
	// called. Clients load these real persisted rows via ordinary history APIs.
	now := time.Now().UTC().Format("2006-01-02T15:04:05.000Z")
	for i, row := range []struct{ id, role, text, parent string }{
		{"fixture-u", "user", "Can both clients see the same project and conversation?", ""},
		{"fixture-a", "assistant", "Yes. This conversation is stored once on the shared Alma backend. Both clients read the same history.", "fixture-u"},
	} {
		msg, _ := json.Marshal(map[string]any{"id": row.id, "role": row.role, "createdAt": now, "parts": []map[string]string{{"type": "text", "text": row.text}}})
		var parent any
		if row.parent != "" {
			parent = row.parent
		}
		if _, err := s.DB().Exec("INSERT INTO chat_messages(id,thread_id,parent_id,slot_id,depth,message,timestamp,metadata,created_at,updated_at) VALUES (?,?,?,?,?,?,?,?,?,?)", row.id, chat.ID, parent, row.id, i, string(msg), now, "{}", now, now); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.DB().Exec("UPDATE chat_threads SET metadata=? WHERE id=?", `{"activePath":["fixture-u","fixture-a"]}`, chat.ID); err != nil {
		t.Fatal(err)
	}
	_, port, err := net.SplitHostPort(strings.TrimPrefix(srv.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	out, _ := json.Marshal(map[string]string{"port": port, "dataDir": dir, "chat": chat.ID, "project": project.ID})
	if err = os.WriteFile(manifest, out, 0600); err != nil {
		t.Fatal(err)
	}
	fmt.Println("Renderer fixture ready")
	deadline := time.Now().Add(2 * time.Minute)
	for time.Now().Before(deadline) {
		if _, err = os.Stat(manifest + ".done"); err == nil {
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("renderer fixture timed out")
}

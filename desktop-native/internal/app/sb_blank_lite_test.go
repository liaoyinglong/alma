package app

import (
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
)

func TestLiteCollaborationBlankChatReuseNative(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	t.Setenv("ALMA_TEST_AUTH_BASE", "http://127.0.0.1:9")
	a, _ := liveApp()
	a.nw.scope = &nwScope{}
	a.sidebarMode = "project"
	a.sidebarShown = true
	a.settingsTree = map[string]any{}
	a.themeSetting = "light"
	main, child := "main", "child"
	stamp := "2026-12-31T00:00:00Z"
	mk := func(id, title, ws string, blank bool) api.Thread {
		return api.Thread{ID: id, Title: title, WorkspaceID: &ws, BlankChat: blank, CreatedAt: stamp, UpdatedAt: stamp}
	}
	a.threads = []api.Thread{mk("t1", "Release checklist", main, false), mk("old1", "New Chat", child, true), mk("old2", "New Chat", child, true), mk("old3", "New Chat", main, true), mk("keep", "Review worktree changes", child, false)}
	a.state("t1").data = &api.ThreadWithMessages{Thread: a.threads[0]}
	a.sb.workspaces = []api.Workspace{{ID: main, Name: "Alma", Path: "/projects/alma", ShowInList: true}, {ID: child, Name: "Alma topic", Path: "/projects/alma-topic", ShowInList: true}}
	a.sb.discovery.branches = map[string]projectBranch{main: {main, main, "main", "/projects/alma", true}, child: {child, main, "feat/project-tree", "/projects/alma-topic", false}}
	a.sbTouch()
	posted := make(chan func(), 256)
	a.post = func(fn func()) { posted <- fn }
	type create struct {
		WorkspaceID, ReuseBlankThreadID string
		BlankChatEligibility            bool
	}
	var calls []create
	rows := map[string]api.Thread{}
	for _, r := range a.threads {
		rows[r.ID] = r
	}
	var mu sync.Mutex
	n := 0
	deletes := 0
	a.client = api.NewClient("http://127.0.0.1:23001")
	a.client.HTTP = &http.Client{Transport: treeTransport(func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		defer mu.Unlock()
		status := 200
		var out any = map[string]any{}
		switch {
		case r.Method == "POST" && r.URL.Path == "/api/threads":
			var req create
			_ = json.NewDecoder(r.Body).Decode(&req)
			calls = append(calls, req)
			if candidate, ok := rows[req.ReuseBlankThreadID]; ok && candidate.BlankChat && sbBlankWorkspace(&candidate) == req.WorkspaceID {
				out = candidate
			} else {
				n++
				row := mk(fmt.Sprintf("fresh%d", n), "New Chat", req.WorkspaceID, true)
				rows[row.ID] = row
				out = row
				status = 201
			}
		case r.Method == "DELETE" && strings.HasPrefix(r.URL.Path, "/api/threads/"):
			deletes++
		case r.Method == "GET" && strings.HasPrefix(r.URL.Path, "/api/threads/"):
			id := strings.TrimPrefix(r.URL.Path, "/api/threads/")
			if row, ok := rows[id]; ok {
				// Actual Node detail read normalizes even an empty path,
				// and its legacy WS/detail payload omits the opt-in hint.
				row.Metadata = json.RawMessage(`{"activePath":[],"_activePathRebuilt":true,"chronology":{"firstUserMessageAt":null,"lastUserMessageAt":null,"coverage":"active-path"}}`)
				rows[id] = row
				row.BlankChat = false
				out = api.ThreadWithMessages{Thread: row, Messages: []api.Message{}}
			} else {
				status = 404
			}
		}
		raw, _ := json.Marshal(out)
		return &http.Response{StatusCode: status, Header: make(http.Header), Body: io.NopCloser(strings.NewReader(string(raw)))}, nil
	})}
	tt := ui.NewTester(a.View, 1100, 760)
	frames := func() {
		for i := 0; i < 35; i++ {
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
	}
	await := func(want func() bool) {
		t.Helper()
		deadline := time.After(3 * time.Second)
		for !want() {
			select {
			case fn := <-posted:
				fn()
			case <-deadline:
				t.Fatal("fixture response timed out")
			}
		}
	}
	count := func() int { mu.Lock(); defer mu.Unlock(); return len(calls) }
	shot := func(name string) {
		dir := os.Getenv("ALMA_BLANK_CHAT_SHOTS")
		if dir == "" {
			dir = os.Getenv("ALMA_LITE_UI_SHOTS")
		}
		if dir != "" {
			tt.SetRendering(true)
			tt.Frame()
			f, e := os.Create(filepath.Join(dir, name+".png"))
			if e != nil {
				t.Fatal(e)
			}
			if e = png.Encode(f, tt.Image()); e != nil {
				t.Fatal(e)
			}
			f.Close()
			tt.SetRendering(false)
		}
	}
	// Test the *actual project tree row IDs*, not the indistinguishable
	// "New Chat" header button / composer title in the rendered text tree.
	blankRows := func() []string {
		var out []string
		for _, item := range a.sb.projItems {
			if item.kind == sbPKRow {
				if row := a.sbThread(item.ti); row != nil && row.Title == api.NewThreadTitle {
					out = append(out, row.ID)
				}
			}
		}
		return out
	}
	frames()
	shot("before-new")
	if rows := blankRows(); len(rows) != 0 || a.threadByID("old1") == nil || a.sbBlankCandidate(child) != nil {
		t.Fatalf("historical rows=%v old1=%v candidate=%v, text=%q", rows, a.threadByID("old1"), a.sbBlankCandidate(child), tt.Texts())
	}
	if !tt.HasText("Release checklist") || !tt.HasText("Review worktree changes") {
		t.Fatalf("fixture did not render the actual tree: %q", tt.Texts())
	}
	if e := tt.Click("New chat in feat/project-tree"); e != nil {
		t.Fatal(e)
	}
	tt.Frame()
	// Double click while the first request callback is still pending.
	a.sbNewThreadIn(child)
	await(func() bool { return a.current == "fresh1" })
	if count() != 1 {
		t.Fatalf("concurrent + sent %d requests", count())
	}
	frames()
	shot("single-empty")
	if rows := blankRows(); len(rows) != 1 || rows[0] != "fresh1" {
		t.Fatalf("selected blank not unique: %v, text=%q", rows, tt.Texts())
	}
	if e := tt.Click("New chat in feat/project-tree"); e != nil {
		t.Fatal(e)
	}
	tt.Frame()
	await(func() bool { return a.sb.blankPending[child] == nil })
	if count() != 2 || a.current != "fresh1" || calls[1].ReuseBlankThreadID != "fresh1" {
		t.Fatalf("repeated new %+v current=%s", calls, a.current)
	}
	// A draft is not an empty chat, even before it reaches the server.
	a.uxDraftTake("fresh1", "Unsaved worktree draft")
	a.sbNewThreadIn(child)
	await(func() bool { return a.current == "fresh2" })
	if a.draft["fresh1"] != "Unsaved worktree draft" || calls[2].ReuseBlankThreadID != "" {
		t.Fatal("draft reused or lost")
	}
	frames()
	shot("draft-kept")
	a.sbNewThreadIn(main)
	await(func() bool { return a.current == "fresh3" })
	if calls[3].WorkspaceID != main || calls[3].ReuseBlankThreadID != "" {
		t.Fatal("cross-worktree reuse")
	}
	a.sbNewThreadIn(child)
	await(func() bool { return a.current == "fresh2" })
	if calls[4].ReuseBlankThreadID != "fresh2" {
		t.Fatal("did not return to owned empty worktree chat")
	}
	await(func() bool { return a.state("fresh2").fetching == 0 })
	if got := a.sbBlankCandidate(child); got == nil || got.ID != "fresh2" || !got.BlankChat {
		t.Fatalf("real empty-detail bookkeeping lost the list eligibility: %+v", got)
	}
	a.sbNewThreadIn(child)
	await(func() bool { return a.sb.blankPending[child] == nil })
	if count() != 6 || calls[5].ReuseBlankThreadID != "fresh2" || a.current != "fresh2" {
		t.Fatal("read blank did not reuse")
	}

	// Real event makes an unopened row visible, not a fresh candidate.
	a.handleEvent(ev("message_added", api.Message{ID: "u", ThreadID: "old1", Message: api.UIMessage{ID: "u", Role: "user"}}))
	if a.sbHideBlank(a.threadByID("old1")) {
		t.Fatal("server message did not restore visibility")
	}
	a.threadByID("old2").IsFavorited = true
	if a.sbHideBlank(a.threadByID("old2")) {
		t.Fatal("favorite hidden")
	}
	a.threadByID("old3").Title = "Renamed"
	if a.sbHideBlank(a.threadByID("old3")) {
		t.Fatal("renamed hidden")
	}
	if deletes != 0 || len(a.threads) != 8 {
		t.Fatalf("history changed: deleted=%d rows=%d", deletes, len(a.threads))
	}
}

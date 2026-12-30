package app

import (
	"context"
	"encoding/json"
	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
	inv "github.com/yetone/alma/desktop-native/internal/projectinventory"
	"image/png"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProjectDiscoveryDoesNotReaddRemovedWorktree(t *testing.T) {
	root := t.TempDir()
	main := filepath.Join(root, "app")
	child := filepath.Join(root, "app topic")
	if e := os.Mkdir(main, 0700); e != nil {
		t.Fatal(e)
	}
	git := func(args ...string) {
		cmd := exec.Command("git", append([]string{"-C", main, "-c", "user.name=Fixture", "-c", "user.email=a@example.invalid"}, args...)...)
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("%s: %s", args, b)
		}
	}
	git("init", "-b", "main")
	git("commit", "--allow-empty", "-m", "first")
	git("worktree", "add", "-b", "topic", child)
	rows := []api.Workspace{{ID: "keep-original-id", Path: main, Name: "My project", ShowInList: true}}
	createN := 0
	create := func(_ context.Context, p, n string) (*api.Workspace, error) {
		createN++
		w := api.Workspace{ID: "checkout-id", Path: p, Name: n, ShowInList: true}
		rows = append(rows, w)
		return &w, nil
	}
	ledger := filepath.Join(root, "seen.json")
	open := []inv.Folder{{Path: main, Name: "Alternate name"}}
	for i := 0; i < 2; i++ {
		bs, added := discoverLocal(context.Background(), rows, open, ledger, create)
		if added != (i == 0) || bs["checkout-id"].Root != "keep-original-id" || rows[0].Name != "My project" || createN != 1 {
			t.Fatalf("refresh %d: %v, %v, calls %d", i, bs, added, createN)
		}
	}
	rows = rows[:1] // removed from Alma, checkout still exists
	bs, added := discoverLocal(context.Background(), rows, open, ledger, create)
	if added || len(bs) != 1 || createN != 1 {
		t.Fatalf("removed checkout came back: %v", bs)
	}
}
func TestProjectDiscoveryLocalBoundary(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	if !localProjectAPI(api.NewClient("http://127.0.0.1:23001")) {
		t.Fatal("local API excluded")
	}
	if localProjectAPI(&api.Client{Remote: true, Base: "http://localhost:1234"}) || localProjectAPI(api.NewClient("https://other.example")) {
		t.Fatal("remote client accepted")
	}
	t.Setenv("ALMA_LITE", "0")
	if localProjectAPI(api.NewClient("http://localhost:23001")) {
		t.Fatal("Full profile changed")
	}
}
func TestProjectWorktreeNativeTree(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	a := New()
	a.threadsReady = true
	a.current = "t1"
	a.threads = []api.Thread{{ID: "t1", Title: "Review worktree changes", UpdatedAt: time.Now().UTC().Format(time.RFC3339)}}
	ts := a.state(a.current)
	ts.data = &api.ThreadWithMessages{Thread: a.threads[0]}
	a.settingsTree = map[string]any{}
	a.sidebarMode = "project"
	a.sidebarShown = true
	at := time.Now().UTC().Format(time.RFC3339)
	main, child := "main-id", "child-id"
	a.threads[0].WorkspaceID = &child
	a.threads[0].Title = "Review worktree changes"
	ts.data.Thread = a.threads[0]
	a.threads = append(a.threads, api.Thread{ID: "t2", Title: "Release checklist", WorkspaceID: &main, UpdatedAt: at})
	a.sb.workspaces = []api.Workspace{{ID: main, Name: "Alma", Path: "/projects/alma", ShowInList: true}, {ID: child, Name: "alma-topic", Path: "/projects/alma-topic", ShowInList: true}, {ID: "other", Name: "Notes", Path: "/projects/notes", ShowInList: true}}
	native := func() { t.Helper(); a.sbTouch(); a.sb.proj.rev++ }
	native()
	tt := ui.NewTester(a.View, 1000, 680)
	frames := func() {
		for i := 0; i < 35; i++ {
			tt.Advance(16 * time.Millisecond)
			tt.Frame()
		}
	}
	shot := func(name string) {
		if d := os.Getenv("ALMA_PROJECT_SHOTS"); d != "" {
			tt.SetRendering(true)
			tt.Frame()
			f, e := os.Create(filepath.Join(d, name+".png"))
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			if e = png.Encode(f, tt.Image()); e != nil {
				t.Fatal(e)
			}
		}
	}
	frames()
	shot("before")
	a.sb.discovery.branches = map[string]projectBranch{main: {main, main, "main", "/projects/alma", true}, child: {child, main, "feat/project-tree", "/projects/alma-topic", false}}
	native()
	frames()
	shot("expanded")
	if !tt.HasText("main · primary") || !tt.HasText("feat/project-tree") || !tt.HasText("Review worktree changes") {
		t.Fatalf("visible main=%v branch=%v chat=%v", tt.HasText("main · primary"), tt.HasText("feat/project-tree"), tt.HasText("Review worktree changes"))
	}
	var order []string
	for _, it := range a.sb.projItems {
		if it.kind == sbPKCheckout {
			order = append(order, it.branch.ID)
		}
		if it.kind == sbPKRow && it.branch.ID != *a.sbThread(it.ti).WorkspaceID {
			t.Fatal("chat under wrong checkout")
		}
	}
	if len(a.sb.proj.groups) != 2 {
		t.Fatalf("duplicate project group: %v", a.sb.proj.groups)
	}
	if strings.Join(order, ",") != "main-id,child-id" {
		t.Fatal(order)
	}
	if e := tt.Click("main · primary"); e != nil {
		t.Fatal(e)
	}
	frames()
	if tt.HasText("Release checklist") || !tt.HasText("Review worktree changes") {
		t.Fatal("checkout fold hid sibling or did not fold")
	}
	if e := tt.Click("Alma"); e != nil {
		t.Fatal(e)
	}
	frames()
	if tt.HasText("feat/project-tree") || !tt.HasText("Review worktree changes") {
		t.Fatal("collapsed repository should still show active chat")
	}
	shot("collapsed")
	if e := tt.Click("Alma"); e != nil {
		t.Fatal(e)
	}
	frames()
	// Only the transport is replaced: exercise the real checkout "+" and the
	// production CreateThread serialization. Never start an Agent or a server.
	sent := make(chan string, 1)
	a.post = func(func()) {}
	a.client = api.NewClient("http://fixture.invalid")
	a.client.HTTP = &http.Client{Transport: treeTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method == "POST" && r.URL.Path == "/api/threads" {
			var body struct{ WorkspaceID string }
			_ = json.NewDecoder(r.Body).Decode(&body)
			sent <- body.WorkspaceID
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader("{}")), Header: make(http.Header)}, nil
	})}
	if e := tt.Click("New chat in feat/project-tree"); e != nil {
		t.Fatal(e)
	}
	tt.Frame() // consume the click on the next immediate-mode frame
	select {
	case id := <-sent:
		if id != child {
			t.Fatalf("new chat targeted %q, want linked checkout %q", id, child)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("no CreateThread request from checkout +")
	}
}

type treeTransport func(*http.Request) (*http.Response, error)

func (f treeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

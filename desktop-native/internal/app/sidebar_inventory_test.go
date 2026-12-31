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

	for i := 0; i < 2; i++ {
		bs, added := discoverLocal(context.Background(), rows, ledger, create, nil)
		if added != (i == 0) || bs["checkout-id"].Root != "keep-original-id" || rows[0].Name != "My project" || createN != 1 {
			t.Fatalf("refresh %d: %v, %v, calls %d", i, bs, added, createN)
		}
	}
	rows = rows[:1] // removed from Alma, checkout still exists
	bs, added := discoverLocal(context.Background(), rows, ledger, create, nil)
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
			defer tt.SetRendering(false)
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

func TestProjectPickerAndArchiveNative(t *testing.T) {
	home := t.TempDir()
	t.Setenv("ALMA_LITE", "1")
	t.Setenv("ALMA_DATA_DIR", home)
	t.Setenv("HC_SOCKET", filepath.Join(home, "none"))
	t.Setenv("HERDR_SOCKET_PATH", filepath.Join(home, "none2"))
	a := New()
	a.threadsReady = true
	a.sidebarMode = "project"
	a.sidebarShown = true
	a.settingsTree = map[string]any{}
	main, child := "repo", "topic"
	at := time.Now().UTC().Format(time.RFC3339)
	a.threads = []api.Thread{{ID: "r", Title: "Release checklist", WorkspaceID: &main, UpdatedAt: at}, {ID: "w", Title: "Review UI", WorkspaceID: &child, UpdatedAt: at}}
	a.sb.workspaces = []api.Workspace{{ID: main, Name: "Alma", Path: filepath.Join(home, "alma"), ShowInList: true}, {ID: child, Name: "Alma checkout", Path: filepath.Join(home, "topic"), ShowInList: true}}
	a.sb.discovery.branches = map[string]projectBranch{main: {main, main, "main", "/projects/alma", true}, child: {child, main, "feat/import", "/projects/topic", false}}
	p := &a.sb.discovery.picker
	p.loaded = true
	p.prefs = loadProjectPrefs(home)
	p.offers = []projectOffer{{
		key: "/projects/winc", root: "/projects/winc", title: "Winc", path: "/projects/winc",
		children: []projectOffer{{key: "/projects/winc-tabs", root: "/projects/winc", title: "feat/native-tabs", path: "/projects/winc-tabs", child: true}},
	}}
	tt := ui.NewTester(a.View, 1000, 680)
	frames := func() {
		for i := 0; i < 24; i++ {
			tt.Advance(20 * time.Millisecond)
			tt.Frame()
		}
	}
	shot := func(name string) {
		if d := os.Getenv("ALMA_PROJECT_SHOTS"); d != "" {
			tt.SetRendering(true)
			defer tt.SetRendering(false)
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
	click := func(label string) {
		t.Helper()
		if e := tt.Click(label); e != nil {
			t.Fatal(e)
		}
		frames()
	}
	frames()
	if tt.HasText("Design / Native panel") {
		t.Fatal("Herdr pane names must not appear in project tree")
	}
	if e := tt.RightClick("Alma"); e != nil {
		t.Fatal(e)
	}
	frames()
	click("Archive project (hide from sidebar)")
	if tt.HasText("feat/import") || tt.HasText("Release checklist") || !loadProjectPrefs(home).Archived[main] {
		t.Fatal("archive must hide and persist entire family")
	}
	shot("archived")
	t.Log("opening native project picker")
	click("Import from Herdr (1)")
	if !tt.HasText("Archived in this sidebar") {
		t.Fatal("missing restore section")
	}
	t.Log("restore entry visible")
	shot("restore")
	click("Restore Alma")
	click("Cancel")
	if !tt.HasText("feat/import") || loadProjectPrefs(home).Archived[main] {
		t.Fatal("restore must keep original checkout and chats")
	}
	shot("restored-tree")
	t.Log("opening native project picker")
	click("Import from Herdr (1)")
	if !p.checked["/projects/winc"] {
		t.Fatal("new offers were not preselected")
	}
	if !tt.HasText("feat/native-tabs") || !tt.HasText("/projects/winc-tabs") {
		t.Fatal("child worktree should be listed under its primary project")
	}
	// Clicking a child label must not uncheck it independently from its root project.
	if tt.HasText("Workbench / Review Center") || !tt.HasText("/projects/winc") {
		t.Fatal("picker header/path missing")
	}
	shot("chooser")
	sent := make(chan string, 2)
	a.post = func(func()) {}
	a.client = api.NewClient("http://127.0.0.1:23232")
	a.client.HTTP = &http.Client{Transport: treeTransport(func(r *http.Request) (*http.Response, error) {
		if r.Method == "POST" && r.URL.Path == "/api/workspaces" {
			var body struct{ Path string }
			_ = json.NewDecoder(r.Body).Decode(&body)
			sent <- body.Path
		}
		return &http.Response{StatusCode: 201, Body: io.NopCloser(strings.NewReader("{\"id\":\"added\"}")), Header: make(http.Header)}, nil
	})}
	click("Save selection")
	var got []string
	deadline := time.After(time.Second)
	for len(got) < 2 {
		select {
		case path := <-sent:
			got = append(got, path)
		case <-deadline:
			t.Fatalf("expected root and child worktree imports, got %v", got)
		}
	}
	if strings.Join(got, ",") != "/projects/winc,/projects/winc-tabs" {
		t.Fatalf("unexpected import order: %v", got)
	}
	if loadProjectPrefs(home).Skip["/projects/winc-tabs"] {
		t.Fatal("child worktree should not be marked skipped when primary is imported")
	}
}

func TestProjectOffersAndDiscoveryGroupWorktrees(t *testing.T) {
	root := t.TempDir()
	other := filepath.Join(root, "alpha")
	main := filepath.Join(root, "d-a-c")
	child := filepath.Join(root, "d-a-c-wt")
	for _, d := range []string{other, main} {
		if e := os.Mkdir(d, 0700); e != nil {
			t.Fatal(e)
		}
	}
	git := func(dir string, args ...string) {
		cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=Fixture", "-c", "user.email=a@example.invalid"}, args...)...)
		if b, e := cmd.CombinedOutput(); e != nil {
			t.Fatalf("%s: %s", args, b)
		}
	}
	git(main, "init", "-b", "main")
	git(main, "commit", "--allow-empty", "-m", "first")
	git(main, "worktree", "add", "-b", "feat/sub", child)

	// When the main repo is not imported yet, its child worktree is grouped inside offer.children.
	offers := projectOffers(context.Background(), nil, []inv.Folder{{Path: other, Name: "alpha"}, {Path: main, Name: "d-a-c"}})
	if len(offers) != 2 {
		t.Fatalf("expected 2 root offers, got %d: %+v", len(offers), offers)
	}
	if offers[1].title != "d-a-c" || len(offers[1].children) != 1 || offers[1].children[0].title != "feat/sub" {
		t.Fatalf("child worktree not nested under d-a-c: %+v", offers)
	}

	// When the main repo is already imported, its child worktree must not appear orphaned under alpha.
	existing := []api.Workspace{{ID: "dac-id", Name: "d-a-c", Path: main, ShowInList: true}}
	offers = projectOffers(context.Background(), existing, []inv.Folder{{Path: other, Name: "alpha"}, {Path: main, Name: "d-a-c"}, {Path: child, Name: "d-a-c-wt"}})
	if len(offers) != 1 || offers[0].title != "alpha" || len(offers[0].children) != 0 {
		t.Fatalf("orphan child leaked into offers: %+v", offers)
	}

	// A previously skipped child worktree of an active imported root is auto-imported.
	skip := map[string]bool{inv.Key(child): true}
	var created []string
	rows := append([]api.Workspace{}, existing...)
	create := func(_ context.Context, p, n string) (*api.Workspace, error) {
		created = append(created, p)
		w := api.Workspace{ID: "wt-id", Path: p, Name: n, ShowInList: true}
		rows = append(rows, w)
		return &w, nil
	}
	bs, added := discoverLocal(context.Background(), rows, filepath.Join(root, "seen.json"), create, skip)
	if !added || len(created) != 1 || inv.Key(created[0]) != inv.Key(child) || bs["wt-id"].Root != "dac-id" {
		t.Fatalf("expected child worktree auto-import, added=%v created=%v bs=%v", added, created, bs)
	}

	// Prefer the Herdr space name over the raw Git branch name for child worktrees,
	// while keeping the primary checkout's branch label when Herdr uses the repo name.
	herdrNames := map[string]string{
		inv.Key(main):  "d-a-c",
		inv.Key(child): "DAC-3872 transaction enhancements",
	}
	bs, added = discoverLocal(context.Background(), rows, filepath.Join(root, "seen.json"), create, nil, herdrNames)
	if added || bs["dac-id"].Label != "main" || bs["wt-id"].Label != "DAC-3872 transaction enhancements" {
		t.Fatalf("expected Herdr child name and primary branch label, got %+v", bs)
	}

	// Project picker keeps the Herdr child name without appending the Git branch.
	offers = projectOffers(context.Background(), nil, []inv.Folder{
		{Path: main, Name: "d-a-c"},
		{Path: child, Name: "DAC-3872 transaction enhancements"},
	})
	if len(offers) != 1 || len(offers[0].children) != 1 || offers[0].children[0].title != "DAC-3872 transaction enhancements" {
		t.Fatalf("expected picker to prefer Herdr child name without branch suffix, got %+v", offers)
	}
}

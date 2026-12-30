package projectinventory

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestOnlyOpenLocalHerdrFolders(t *testing.T) {
	// Use a short synthetic Unix socket path (sockaddr_un limit).
	base, e := os.MkdirTemp("", "prj")
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(base)
	p := filepath.Join(base, "s")
	t.Setenv("HERDR_APP_HOME", filepath.Join(base, "fixture-no-app"))
	t.Setenv("HC_SOCKET", p)
	t.Setenv("HERDR_SOCKET_PATH", p+"legacy")
	if f := HerdrFolders(); len(f) != 0 {
		t.Fatal(f)
	}
	for _, core := range []bool{true, false} {
		client, c := net.Pipe()
		done := make(chan error, 1)
		go func() {
			var e error
			defer c.Close()
			var q struct {
				Method string
				Params map[string]string
			}
			if e = json.NewDecoder(bufio.NewReader(c)).Decode(&q); e != nil {
				done <- e
				return
			}
			if core {
				if q.Method != "doc.get" || q.Params["name"] != "herdr-app" {
					done <- fmt.Errorf("unexpected call %v", q)
					return
				}
				_, e = fmt.Fprintf(c, `{"id":1,"result":{"value":{"spaces":[{"folder":%q,"name":"project","tabs":[{"name":"Design","root":{"children":[{"title":"Review UI","content":{"terminal":"t1"}}]}}]},{"folder":%q,"name":"remote","tabs":[{"root":{"children":[{"content":{"terminal":"other-host/t1"}}]}}]}]}}}`+"\n", base, base)
			} else {
				if q.Method != "workspace.list" {
					done <- fmt.Errorf("unexpected call %v", q)
					return
				}
				_, e = fmt.Fprintf(c, `{"id":"alma-project-list","result":{"type":"workspace_list","workspaces":[{"worktree":{"checkout_path":%q},"label":"project"},{"folder":"relative"},{"folder":%q,"machine":"remote"}]}}`+"\n", base, base)
			}
			done <- e
		}()
		var got []Folder
		if core {
			got, _ = readCore(client)
		} else {
			got = readLegacy(func(method string, out any) bool {
				if method != "workspace.list" {
					return false
				}
				return legacyRequest(client, method, out)
			})
		}
		client.Close()
		if e = <-done; e != nil {
			t.Fatal(e)
		}
		if core && len(got) == 1 && (len(got[0].Panels) != 1 || got[0].Panels[0] != "Design / Review UI") {
			t.Fatalf("missing old explicit pane name: %+v", got)
		}
		if len(got) != 1 || got[0].Path != base || got[0].Name != "project" {
			t.Fatalf("core=%v: %+v", core, got)
		}
	}
}

func TestLegacyExplicitPanelNamesAndWorkspaceFolder(t *testing.T) {
	dir := t.TempDir()
	var called []string
	rows := readLegacy(func(method string, out any) bool {
		called = append(called, method)
		var body string
		switch method {
		case "workspace.list":
			body = `{"workspaces":[{"workspace_id":"w1","label":"My editor"}]}`
		case "tab.list":
			body = `{"tabs":[{"tab_id":"t1","workspace_id":"w1","label":"Review"}]}`
		case "pane.list":
			body = fmt.Sprintf(`{"panes":[{"workspace_id":"w1","tab_id":"t1","label":"Sidebar","cwd":%q,"terminal_title":"ignored runtime output"}]}`, dir)
		default:
			t.Fatalf("unexpected call: %v", method)
		}
		return json.Unmarshal([]byte(body), out) == nil
	})
	if len(called) != 3 || len(rows) != 1 || rows[0].Path != dir || len(rows[0].Panels) != 1 || rows[0].Panels[0] != "Review / Sidebar" {
		t.Fatalf("%v %+v", called, rows)
	}
}

// Wire shapes from Herdr App src/mirror.rs, src/window.rs::world and
// Core's ListParams/Public. All IDs and paths here are synthetic.
func TestCoreUsesLiveFoldersAndAppSpaceNames(t *testing.T) {
	home := t.TempDir()
	a := filepath.Join(home, "alpha repo")
	b := filepath.Join(home, "beta repo")
	for _, p := range []string{a, b, filepath.Join(a, "src")} {
		if err := os.MkdirAll(p, 0700); err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []string{a, b} {
		git(t, p, "init", "-b", "main")
		git(t, p, "commit", "--allow-empty", "-m", "fixture")
	}
	client, server := net.Pipe()
	defer client.Close()
	done := make(chan error, 1)
	go func() {
		defer server.Close()
		dec := json.NewDecoder(server)
		for i, method := range []string{"doc.get", "hello", "terminal.list"} {
			var q struct {
				ID     int
				Method string
				Params map[string]any
			}
			if err := dec.Decode(&q); err != nil {
				done <- err
				return
			}
			if q.ID != i+1 || q.Method != method {
				done <- fmt.Errorf("unexpected RPC %v", q)
				return
			}
			var body string
			switch method {
			case "doc.get":
				body = fmt.Sprintf(`{"value":{"spaces":[{"id":"spa","name":"","folder":%q,"tabs":[{"id":"ta","name":"Build","root":{"type":"row","children":[{"type":"block","title":"Editor","content":{"terminal":"t1"}}]}}]},{"id":"spb","name":"","folder":%q,"tabs":[{"id":"tb","name":"Review","root":{"content":{"terminal":"t2"}}}]},{"id":"sp-home","name":"","folder":%q,"tabs":[{"root":{"content":{"terminal":"t3"}}}]},{"id":"sp-remote","folder":%q,"tabs":[{"root":{"content":{"terminal":"other/t1"}}}]},{"id":"sp-empty","folder":"","tabs":[]}]}}`, home, home, home, a)
			case "hello":
				body = `{"core":{"id":"fixtureid","name":"fixture"},"generation":1,"framed":false}`
			case "terminal.list":
				if q.Params["on"] != "fixtureid" {
					done <- fmt.Errorf("must scope metadata to local core: %+v", q)
					return
				}
				body = fmt.Sprintf(`{"terminals":[{"address":"t1","state":"live","cwd":%q,"foreground":{"cwd":%q},"argv":["ignored"]},{"address":"t2","state":"live","cwd":%q,"foreground":{"cwd":%q}},{"address":"t3","cwd":%q,"foreground":{"cwd":%q}},{"address":"other/t1","cwd":%q},{"address":"t4","state":"finished","cwd":%q}]}`, home, filepath.Join(a, "src"), home, b, home, home, b, b)
			}
			if _, err := fmt.Fprintf(server, `{"jsonrpc":"2.0","id":%d,"result":%s}`+"\n", q.ID, body); err != nil {
				done <- err
				return
			}
		}
		done <- nil
	}()
	s, ok := readCoreSnapshot(client)
	if err := <-done; err != nil || !ok {
		t.Fatalf("core fixture: %v %v", ok, err)
	}
	if len(s.terminals) != 3 {
		t.Fatalf("unexpected local live metadata count: %d", len(s.terminals))
	}
	// The doc's two spaces both still say Home. Its two live terminal CWDs
	// resolve to different repositories and the App has chosen their names.
	var app []appSpace
	if err := json.Unmarshal([]byte(`[{"id":"spa","name":"same label","machine":null,"tabs":[{"id":"ta","name":"Build","terminals":[{"terminal":"t1"}]}]},{"id":"spb","name":"same label","machine":null,"tabs":[{"id":"tb","name":"Review","terminals":[{"terminal":"t2"}]}]},{"id":"sp-home","name":"~","tabs":[{"terminals":[{"terminal":"t3"}]}]},{"id":"remote/sp-remote","name":"remote","machine":"remote","tabs":[]},{"id":"sp-empty","name":"Empty","tabs":[]}]`), &app); err != nil {
		t.Fatal(err)
	}
	got := snapshotFolders(context.Background(), s, app, home)
	if len(got) != 2 || Key(got[0].Path) != Key(a) || Key(got[1].Path) != Key(b) || got[0].Name != "same label" || got[1].Name != "same label" || !slices.Equal(got[0].Panels, []string{"Build / Editor"}) || !slices.Equal(got[1].Panels, []string{"Review"}) {
		t.Fatalf("wrong import: %+v", got)
	}
	inventory := Scan(context.Background(), nil, got)
	if len(inventory.Folders) != 2 || len(inventory.Trees) != 2 {
		t.Fatalf("duplicate names collapsed independent repos: %+v", inventory)
	}
}

func TestCoreEndpointSelectionDoesNotMergeUnrelatedSessions(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "repo")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	snapshot := func(id, folder string) coreSnapshot {
		return coreSnapshot{doc: coreDocument{Spaces: []coreSpace{{ID: id, Folder: folder}}}}
	}
	stale := snapshot("stale-id", home)
	correct := snapshot("active-id", dir)
	app := []appSpace{{ID: "active-id", Name: "Correct App"}}
	read := func(p string) (coreSnapshot, bool) {
		switch p {
		case "stale":
			return stale, true
		case "active":
			return correct, true
		}
		return coreSnapshot{}, false
	}
	var queried []string
	probe := func(p string) (coreDocument, bool) { v, ok := read(p); return v.doc, ok }
	readSelected := func(p string) (coreSnapshot, bool) { queried = append(queried, p); return read(p) }
	legacyCalled := false
	legacy := func() []Folder { legacyCalled = true; return []Folder{{Path: dir, Name: "Legacy"}} }
	result := selectCoreFolders(context.Background(), []string{"stale", "active"}, app, true, home, probe, readSelected, legacy)
	if len(result) != 1 || result[0].Name != "Correct App" || legacyCalled || !slices.Equal(queried, []string{"active"}) {
		t.Fatalf("wrong active profile: %+v", result)
	}
	if result = selectCoreFolders(context.Background(), []string{"stale"}, app, true, home, probe, readSelected, legacy); len(result) != 0 || legacyCalled {
		t.Fatal("fell back to unrelated session")
	}
	if result = selectCoreFolders(context.Background(), []string{"stale", "active"}, nil, false, home, probe, readSelected, legacy); len(result) != 1 || result[0].Path != dir || legacyCalled {
		t.Fatalf("home-only doc hid valid later session: %+v", result)
	}
	if result = selectCoreFolders(context.Background(), []string{"missing"}, []appSpace{{ID: "remote/x", Machine: "remote"}}, true, home, probe, readSelected, legacy); len(result) != 0 || legacyCalled {
		t.Fatal("remote-only app fell back to legacy")
	}
	if result = selectCoreFolders(context.Background(), []string{"missing"}, nil, false, home, probe, readSelected, legacy); len(result) != 1 || !legacyCalled {
		t.Fatal("legacy fallback missing")
	}
}
func TestWindowsCorePipeNamesAndLocalControlMetadata(t *testing.T) {
	names := []string{"herdr-core-FixtureUser-profile42.sock", "herdr-core-FixtureUser-default.holder.a1.sock", "herdr-core-Other-profile42.sock", "herdr-core-FixtureUser-default.sock"}
	got := windowsCorePaths("Fixture.User", "", names)
	want := []string{`\\.\pipe\herdr-core-FixtureUser-default.sock`, `\\.\pipe\herdr-core-FixtureUser-herdr-app.sock`, `\\.\pipe\herdr-core-FixtureUser-profile42.sock`}
	if !slices.Equal(got, want) {
		t.Fatalf("wrong pipes: %v want %v", got, want)
	}
	if got := windowsCorePaths("用户", "specific", nil); !slices.Equal(got, []string{`\\.\pipe\herdr-core--specific.sock`}) {
		t.Fatalf("Unicode-only Windows login: %v", got)
	}
	if got := windowsCorePaths("Fixture.User", "specific", names); !slices.Equal(got, []string{`\\.\pipe\herdr-core-FixtureUser-specific.sock`}) {
		t.Fatalf("explicit session expanded: %v", got)
	}
	c, s := net.Pipe()
	defer c.Close()
	done := make(chan error, 1)
	go func() {
		defer s.Close()
		var q map[string]any
		if err := json.NewDecoder(s).Decode(&q); err != nil || len(q) != 1 || q["ls"] != true {
			done <- fmt.Errorf("wrong App call %v %v", q, err)
			return
		}
		_, err := fmt.Fprintln(s, `{"spaces":[{"id":"spA","name":"Repo A","folder":"C:\\Users\\fixture","machine":null,"tabs":[{"name":"1","terminals":[{"terminal":"t1","app":"irrelevant"}]}]},{"id":"spB","name":"Repo B","folder":"D:\\some workspace\\repo","machine":null,"tabs":[]},{"id":"remote/spC","machine":"remote","tabs":[]}],"recent":[]}`)
		done <- err
	}()
	app, ok := readApp(c)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	if !ok || len(app) != 3 || app[0].Folder != `C:\Users\fixture` || app[1].Folder != `D:\some workspace\repo` || app[2].local() {
		t.Fatalf("wrong Windows App schema: %+v", app)
	}
}

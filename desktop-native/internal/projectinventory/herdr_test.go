package projectinventory

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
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

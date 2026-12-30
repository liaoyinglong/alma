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
				_, e = fmt.Fprintf(c, `{"id":1,"result":{"value":{"spaces":[{"folder":%q,"name":"project"},{"folder":%q,"name":"remote","tabs":[{"root":{"children":[{"content":{"terminal":"other-host/t1"}}]}}]}]}}}`+"\n", base, base)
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
			got = readLegacy(client)
		}
		client.Close()
		if e = <-done; e != nil {
			t.Fatal(e)
		}
		if len(got) != 1 || got[0].Path != base || got[0].Name != "project" {
			t.Fatalf("core=%v: %+v", core, got)
		}
	}
}

//go:build windows

package projectinventory

import (
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"golang.org/x/sys/windows"
)

// Exercise the real Windows named-pipe client, not Wine or a POSIX socket
// standing in for it. The server is a fresh in-process fixture, never a
// user's Herdr Core, with only the three allowed metadata methods.
func TestWindowsNamedPipeRoundTrip(t *testing.T) {
	name := "herdr-core-fixtureuser-" + filepath.Base(t.TempDir()) + ".sock"
	path := `\\.\pipe\` + name
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateNamedPipe(p, windows.PIPE_ACCESS_DUPLEX, windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_WAIT|windows.PIPE_REJECT_REMOTE_CLIENTS, 1, 8192, 8192, 0, nil)
	if err != nil {
		t.Fatal(err)
	}
	server := os.NewFile(uintptr(h), path)
	defer server.Close()
	if !slices.ContainsFunc(windowsPipeNames(), func(s string) bool { return strings.EqualFold(s, name) }) {
		t.Fatal("actual fixture named pipe was not discovered")
	}
	result := make(chan error, 1)
	go func() {
		defer server.Close()
		if e := windows.ConnectNamedPipe(h, nil); e != nil && e != windows.ERROR_PIPE_CONNECTED {
			result <- e
			return
		}
		dec := json.NewDecoder(server)
		for i, method := range []string{"doc.get", "hello", "terminal.list"} {
			var q struct {
				ID     int
				Method string
				Params map[string]any
			}
			if e := dec.Decode(&q); e != nil {
				result <- e
				return
			}
			if q.ID != i+1 || q.Method != method {
				result <- fmt.Errorf("unexpected request %v", q)
				return
			}
			var body string
			switch method {
			case "doc.get":
				body = `{"value":{"spaces":[{"id":"sp-fixture","folder":"C:\\Users\\fixture","tabs":[{"root":{"content":{"terminal":"t1"}}}]}]}}`
			case "hello":
				body = `{"core":{"id":"fixture-core","name":"fixture"},"generation":1}`
			case "terminal.list":
				if q.Params["on"] != "fixture-core" {
					result <- fmt.Errorf("not local")
					return
				}
				body = `{"terminals":[{"address":"t1","cwd":"C:\\Users\\fixture","foreground":{"cwd":"D:\\Work Space\\alpha"},"state":"live"}]}`
			}
			if _, e := fmt.Fprintf(server, `{"jsonrpc":"2.0","id":%d,"result":%s}`+"\n", q.ID, body); e != nil {
				result <- e
				return
			}
		}
		result <- nil
	}()
	s, ok := coreFolders(path)
	if !ok {
		t.Fatal("real Windows Core pipe read failed")
	}
	if e := <-result; e != nil {
		t.Fatal(e)
	}
	if s.doc.Spaces[0].Folder != `C:\Users\fixture` || s.terminals["t1"].Foreground.Cwd != `D:\Work Space\alpha` {
		t.Fatal("lost Windows path")
	}
}

func TestHerdrAppControlSocket(t *testing.T) {
	// Herdr App implements a local AF_UNIX socket on both Windows and Unix.
	// Use its exact path and request, in a private fixture directory.
	root, e := os.MkdirTemp("", "ha")
	if e != nil {
		t.Fatal(e)
	}
	defer os.RemoveAll(root)
	t.Setenv("HERDR_APP_HOME", root)
	listener, e := net.Listen("unix", filepath.Join(root, "herdr-app.sock"))
	if e != nil {
		t.Fatal(e)
	}
	defer listener.Close()
	done := make(chan error, 1)
	go func() {
		c, e := listener.Accept()
		if e != nil {
			done <- e
			return
		}
		defer c.Close()
		var q map[string]any
		if e = json.NewDecoder(c).Decode(&q); e != nil || q["ls"] != true || len(q) != 1 {
			done <- fmt.Errorf("unexpected request %v %v", q, e)
			return
		}
		_, e = fmt.Fprintln(c, `{"spaces":[{"id":"synthetic","name":"Local Work","folder":"","machine":null,"tabs":[]}]}`)
		done <- e
	}()
	s, ok := appSpaces()
	if e := <-done; e != nil || !ok || len(s) != 1 || s[0].Name != "Local Work" {
		t.Fatalf("app control: %+v %v %v", s, ok, e)
	}
}

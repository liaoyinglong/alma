package projectinventory

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Modern Herdr.app stores the open Spaces in the Core layout document. Read
// only the metadata needed to identify the Space, never terminal.list, screen,
// agent or process data and never doc.set. Legacy Herdr uses workspace.list.
func HerdrFolders() []Folder {
	for _, p := range corePaths() {
		if rows, ok := coreFolders(p); ok {
			return rows
		}
	}
	return legacyFolders()
}

type layoutNode struct {
	Title    string
	Content  struct{ Terminal string }
	Children []layoutNode
}

func (n layoutNode) remote() bool {
	if strings.Contains(n.Content.Terminal, "/") {
		return true
	}
	for _, c := range n.Children {
		if c.remote() {
			return true
		}
	}
	return false
}
func coreFolders(p string) ([]Folder, bool) {
	c, e := dial(p)
	if e != nil {
		return nil, false
	}
	defer c.Close()
	return readCore(c)
}
func readCore(c io.ReadWriter) ([]Folder, bool) {
	if _, e := io.WriteString(c, "{\"jsonrpc\":\"2.0\",\"id\":1,\"method\":\"doc.get\",\"params\":{\"name\":\"herdr-app\"}}\n"); e != nil {
		return nil, false
	}
	var r struct {
		ID     int
		Result struct {
			Value *struct {
				Spaces []struct {
					Name, Folder, Machine string
					Tabs                  []struct {
						Name string
						Root layoutNode
					}
				}
			}
		}
	}
	if json.NewDecoder(io.LimitReader(c, 1<<20)).Decode(&r) != nil || r.ID != 1 || r.Result.Value == nil {
		return nil, false
	}
	var out []Folder
	for _, s := range r.Result.Value.Spaces {
		remote := s.Machine != ""
		for _, t := range s.Tabs {
			remote = remote || t.Root.remote()
		}
		if !remote && dir(s.Folder) {
			f := Folder{Path: s.Folder, Name: s.Name}
			for _, t := range s.Tabs {
				label := strings.TrimSpace(t.Name)
				var panes []string
				t.Root.names(&panes)
				if len(panes) == 0 && label != "" {
					f.Panels = append(f.Panels, label)
				}
				for _, name := range panes {
					if label != "" && label != name {
						name = label + " / " + name
					}
					f.Panels = append(f.Panels, name)
				}
			}
			out = append(out, f)
		}
	}
	return out, true
}
func corePaths() []string {
	if s := os.Getenv("HC_SOCKET"); s != "" {
		return []string{s}
	}
	sessions := []string{"herdr-app", "default"}
	if n := os.Getenv("HC_SESSION"); n != "" {
		if n == "." || n == ".." || strings.ContainsAny(n, `/\:`) {
			return nil
		}
		sessions = []string{n}
	}
	if runtime.GOOS == "windows" {
		user := strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
				return r
			}
			return -1
		}, os.Getenv("USERNAME"))
		if user == "" {
			return nil
		}
		var p []string
		for _, s := range sessions {
			p = append(p, `\\.\pipe\herdr-core-`+user+"-"+s+".sock")
		}
		return p
	}
	run := os.Getenv("XDG_RUNTIME_DIR")
	if run == "" && runtime.GOOS == "linux" {
		run = fmt.Sprintf("/run/user/%d", os.Getuid())
	}
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" {
		home, e := os.UserHomeDir()
		if e == nil {
			state = filepath.Join(home, ".local", "state")
		}
	}
	var p []string
	for _, s := range sessions {
		for _, b := range []string{run, state} {
			if b != "" {
				p = append(p, filepath.Join(b, "herdr-core", s+".sock"), filepath.Join(b, "herdr-core", s, s+".sock"))
			}
		}
	}
	return p
}

// Same naming rule as core-snapshot.ts paneNamesIn: a title on a terminal
// block is a user rename, not an ever-changing shell/window title.
func (n layoutNode) names(out *[]string) {
	if n.Content.Terminal != "" && strings.TrimSpace(n.Title) != "" {
		*out = append(*out, strings.TrimSpace(n.Title))
	}
	for _, child := range n.Children {
		child.names(out)
	}
}

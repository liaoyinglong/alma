package projectinventory

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Three bounded, read-only metadata calls, at most. The socket client has no
// subscription, process launch, input, scrollback, transcript or command API.
func legacyFolders() []Folder {
	path := socketPath()
	if path == "" {
		return nil
	}
	return readLegacy(func(method string, out any) bool {
		c, e := dial(path)
		if e != nil {
			return false
		}
		defer c.Close()
		return legacyRequest(c, method, out)
	})
}
func legacyRequest(c io.ReadWriter, method string, out any) bool {
	if e := json.NewEncoder(c).Encode(struct {
		ID     string   `json:"id"`
		Method string   `json:"method"`
		Params struct{} `json:"params"`
	}{"alma-project-list", method, struct{}{}}); e != nil {
		return false
	}
	var r struct {
		ID     string
		Result json.RawMessage
	}
	return json.NewDecoder(io.LimitReader(c, 1<<20)).Decode(&r) == nil && r.ID == "alma-project-list" && json.Unmarshal(r.Result, out) == nil
}

type legacySpace struct {
	ID                     string `json:"workspace_id"`
	Label, Folder, Machine string
	Worktree               struct {
		Checkout string `json:"checkout_path"`
		Root     string `json:"repo_root"`
	}
}
type legacyTab struct {
	ID        string `json:"tab_id"`
	Workspace string `json:"workspace_id"`
	Label     string
}
type legacyPane struct {
	Workspace           string `json:"workspace_id"`
	Tab                 string `json:"tab_id"`
	Label, Cwd, Machine string
}

func readLegacy(call func(string, any) bool) []Folder {
	var ws struct{ Workspaces []legacySpace }
	if !call("workspace.list", &ws) || len(ws.Workspaces) == 0 {
		return nil
	}
	var tabs struct{ Tabs []legacyTab }
	var panes struct{ Panes []legacyPane }
	call("tab.list", &tabs)
	call("pane.list", &panes)
	var result []Folder
	home, _ := os.UserHomeDir()
	for _, w := range ws.Workspaces {
		if w.Machine != "" {
			continue
		}
		path := w.Folder
		if path == "" {
			path = w.Worktree.Checkout
		}
		if path == "" {
			path = w.Worktree.Root
		}
		f := Folder{Name: w.Label}
		var best string
		counts := map[string]int{}
		tabName := map[string]string{}
		named := map[string]bool{}
		for _, t := range tabs.Tabs {
			if t.Workspace == w.ID {
				tabName[t.ID] = strings.TrimSpace(t.Label)
			}
		}
		for _, p := range panes.Panes {
			if p.Workspace != w.ID || p.Machine != "" {
				continue
			}
			if p.Cwd != "" {
				counts[p.Cwd]++
				if best == "" || counts[p.Cwd] > counts[best] {
					best = p.Cwd
				}
			}
			if n := strings.TrimSpace(p.Label); n != "" {
				if t := tabName[p.Tab]; t != "" && t != n {
					n = t + " / " + n
				}
				named[p.Tab] = true
				if !slices.Contains(f.Panels, n) {
					f.Panels = append(f.Panels, n)
				}
			}
		}
		for _, t := range tabs.Tabs {
			if name := tabName[t.ID]; t.Workspace == w.ID && !named[t.ID] && name != "" && !slices.Contains(f.Panels, name) {
				f.Panels = append(f.Panels, name)
			}
		}
		// The same most-common pane cwd fallback as electron/herdr/task.ts
		// folderOf, but don't propose an entire home/drive just because a shell
		// has no explicit project.
		if path == "" && best != "" && filepath.Clean(best) != filepath.Clean(home) && filepath.Dir(best) != best {
			path = best
		}
		if usefulFolder(path, home) {
			f.Path = path
			result = append(result, f)
		}
	}
	return result
}

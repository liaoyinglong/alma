package projectinventory

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"time"
)

// Herdr.app's saved folder is where a Space started, not necessarily where
// it works now. Inspect only the local layout, the open App's Space IDs/names
// and Core's local cwd metadata. No screen, terminal input, argv, output,
// transcript, process inspection, mutation or remote RPC.
func HerdrFolders() []Folder {
	ctx, cancel := context.WithTimeout(context.Background(), 8*time.Second)
	defer cancel()
	app, appOK := appSpaces()
	home, _ := os.UserHomeDir()
	paths, pinned := corePaths(appOK)
	fallback := legacyFolders
	if pinned {
		fallback = func() []Folder { return nil }
	}
	return selectCoreFolders(ctx, paths, app, appOK, home, coreDocumentAt, coreFolders, fallback)
}

type layoutNode struct {
	Title    string
	Content  struct{ Terminal string }
	Children []layoutNode
	Floating []layoutNode
}
type coreTab struct {
	ID, Name string
	Root     layoutNode
}
type coreSpace struct {
	ID, Name, Folder, Machine string
	Tabs                      []coreTab
}
type coreDocument struct{ Spaces []coreSpace }
type coreTerminal struct {
	Address, Cwd, State string
	Foreground          struct{ Cwd string }
}
type coreSnapshot struct {
	doc       coreDocument
	terminals map[string]coreTerminal
}
type appSpace struct {
	ID, Name, Folder, Machine string
	Tabs                      []struct {
		ID, Name  string
		Terminals []struct{ Terminal string }
	}
}

// Read the very same local control endpoint as official herdr-app ls, not a
// command which might launch a Core/GUI. Only Space IDs, labels, folder and
// local terminal addresses are decoded; other fields are discarded.
func appSpaces() ([]appSpace, bool) {
	base := os.Getenv("HERDR_APP_HOME")
	if base == "" {
		h, e := os.UserHomeDir()
		if e != nil {
			return nil, false
		}
		base = filepath.Join(h, ".config", "herdr-app")
	}
	p := filepath.Join(base, "herdr-app.sock")
	if !filepath.IsAbs(p) || network(p) {
		return nil, false
	}
	c, e := net.DialTimeout("unix", p, 300*time.Millisecond)
	if e != nil {
		return nil, false
	}
	defer c.Close()
	if c.SetDeadline(time.Now().Add(800*time.Millisecond)) != nil {
		return nil, false
	}
	return readApp(c)
}
func readApp(c io.ReadWriter) ([]appSpace, bool) {
	if _, e := io.WriteString(c, "{\"ls\":true}\n"); e != nil {
		return nil, false
	}
	var r struct {
		Spaces *[]appSpace
		Error  json.RawMessage
	}
	if json.NewDecoder(io.LimitReader(c, 1<<20)).Decode(&r) != nil || r.Spaces == nil || len(r.Error) > 0 && string(r.Error) != "null" {
		return nil, false
	}
	return *r.Spaces, true
}
func localAddress(a string) bool { return a != "" && !strings.ContainsAny(a, "/\\") }
func (n layoutNode) remote() bool {
	if n.Content.Terminal != "" && !localAddress(n.Content.Terminal) {
		return true
	}
	for _, c := range append(slices.Clone(n.Children), n.Floating...) {
		if c.remote() {
			return true
		}
	}
	return false
}
func (n layoutNode) addresses(out *[]string) {
	if localAddress(n.Content.Terminal) {
		*out = append(*out, n.Content.Terminal)
	}
	for _, c := range n.Children {
		c.addresses(out)
	}
	for _, c := range n.Floating {
		c.addresses(out)
	}
}
func (n layoutNode) names(out *[]string) {
	if n.Content.Terminal != "" && strings.TrimSpace(n.Title) != "" {
		*out = append(*out, strings.TrimSpace(n.Title))
	}
	for _, c := range n.Children {
		c.names(out)
	}
	for _, c := range n.Floating {
		c.names(out)
	}
}
func (s coreSpace) local() bool {
	if s.Machine != "" || strings.Contains(s.ID, "/") {
		return false
	}
	for _, t := range s.Tabs {
		if t.Root.remote() {
			return false
		}
	}
	return true
}
func (s appSpace) local() bool {
	if s.Machine != "" || strings.Contains(s.ID, "/") {
		return false
	}
	for _, t := range s.Tabs {
		for _, p := range t.Terminals {
			if !localAddress(p.Terminal) {
				return false
			}
		}
	}
	return true
}

func coreDial(p string) (io.ReadWriteCloser, error) {
	if runtime.GOOS == "windows" && !strings.HasPrefix(strings.ToLower(p), `\\.\pipe\`) {
		return nil, &os.PathError{Op: "dial", Path: p, Err: os.ErrInvalid}
	}
	return dial(p)
}
func coreDocumentAt(p string) (coreDocument, bool) {
	c, e := coreDial(p)
	if e != nil {
		return coreDocument{}, false
	}
	defer c.Close()
	return readCoreDocument(c)
}
func coreFolders(p string) (coreSnapshot, bool) {
	c, e := coreDial(p)
	if e != nil {
		return coreSnapshot{}, false
	}
	defer c.Close()
	return readCoreSnapshot(c)
}
func coreRequest(c io.ReadWriter, id int, method string, params any, out any) bool {
	q := struct {
		JSONRPC string `json:"jsonrpc"`
		ID      int    `json:"id"`
		Method  string `json:"method"`
		Params  any    `json:"params"`
	}{"2.0", id, method, params}
	if json.NewEncoder(c).Encode(q) != nil {
		return false
	}
	var r struct {
		ID     int
		Result json.RawMessage
		Error  json.RawMessage
	}
	if json.NewDecoder(io.LimitReader(c, 4<<20)).Decode(&r) != nil || r.ID != id || len(r.Error) > 0 && string(r.Error) != "null" || len(r.Result) == 0 || string(r.Result) == "null" {
		return false
	}
	return json.Unmarshal(r.Result, out) == nil
}
func readCoreDocument(c io.ReadWriter) (coreDocument, bool) {
	var r struct{ Value *coreDocument }
	if !coreRequest(c, 1, "doc.get", map[string]string{"name": "herdr-app"}, &r) || r.Value == nil || r.Value.Spaces == nil {
		return coreDocument{}, false
	}
	return *r.Value, true
}
func readCoreSnapshot(c io.ReadWriter) (coreSnapshot, bool) {
	doc, ok := readCoreDocument(c)
	if !ok {
		return coreSnapshot{}, false
	}
	snap := coreSnapshot{doc: doc, terminals: map[string]coreTerminal{}}

	// hello's ID (not a machine's display name) is the local selector. The
	// official terminal.list implementation skips remote peers when on is
	// present; without it Core may query connected machines. If this old Core
	// cannot prove its own ID, use only explicit non-home local layout folders.
	var h struct{ Core struct{ ID string } }
	if !coreRequest(c, 2, "hello", map[string]any{"generation": 1, "framed": false}, &h) || h.Core.ID == "" || strings.ContainsAny(h.Core.ID, "/\\:") {
		return snap, true
	}
	var list struct{ Terminals []coreTerminal }
	if coreRequest(c, 3, "terminal.list", map[string]string{"on": h.Core.ID}, &list) {
		for _, t := range list.Terminals {
			if localAddress(t.Address) && (t.State == "" || t.State == "live") {
				snap.terminals[t.Address] = t
			}
		}
	}
	return snap, true
}

// Existing direct-reader tests and legacy layout-only compatibility.
func readCore(c io.ReadWriter) ([]Folder, bool) {
	s, ok := readCoreSnapshot(c)
	if !ok {
		return nil, false
	}
	home, _ := os.UserHomeDir()
	return snapshotFolders(context.Background(), s, nil, home), true
}

// A live App is authoritative: select the Core whose local layout IDs match
// that window, not a different default session. Never merge unrelated session
// documents. No proven match => no import (not a legacy/home guess).
func selectCoreFolders(ctx context.Context, paths []string, app []appSpace, appOK bool, home string, probe func(string) (coreDocument, bool), read func(string) (coreSnapshot, bool), legacy func() []Folder) []Folder {
	if appOK {
		var local []appSpace
		for _, s := range app {
			if s.local() && s.ID != "" {
				local = append(local, s)
			}
		}
		if len(local) == 0 {
			return nil
		}
		match := func(doc coreDocument) int {
			n := 0
			for _, a := range local {
				for _, d := range doc.Spaces {
					if d.local() && d.ID == a.ID {
						n++
						break
					}
				}
			}
			return n
		}
		best, score := "", 0
		for _, p := range paths {
			if ctx.Err() != nil {
				break
			}
			d, ok := probe(p)
			if !ok {
				continue
			}
			n := match(d)
			if n > score {
				best, score = p, n
			}
			if n == len(local) {
				break
			}
		}
		if best == "" || ctx.Err() != nil {
			return nil
		}
		// Read terminal paths only from the Core that actually backs the
		// current App. Recheck the doc in case it changed after the probe.
		s, ok := read(best)
		if !ok || match(s.doc) == 0 {
			return nil
		}
		return snapshotFolders(ctx, s, local, home)
	}
	// App closed/unavailable: use the first populated Core. Do not let an
	// empty/home-only document suppress another valid session. Do not mix
	// legacy rows when a modern Core has answered.
	answered := false
	for _, p := range paths {
		if ctx.Err() != nil {
			break
		}
		s, ok := read(p)
		if !ok {
			continue
		}
		answered = true
		if folders := snapshotFolders(ctx, s, nil, home); len(folders) > 0 {
			return folders
		}
	}
	if answered || ctx.Err() != nil {
		return nil
	}
	return legacy()
}

func usefulFolder(p, home string) bool {
	k := Key(p)
	return k != "" && dir(p) && (home == "" || k != Key(home)) && filepath.Dir(filepath.Clean(p)) != filepath.Clean(p)
}

// Use the first terminal as Herdr.app does; never turn the pane itself into
// another project. Prefer its real checkout top-level, even inside a worktree.
func chooseFolder(ctx context.Context, s coreSpace, addresses []string, terms map[string]coreTerminal, home string) string {
	for _, a := range addresses {
		t, ok := terms[a]
		if !ok {
			continue
		}
		p := t.Foreground.Cwd
		if p == "" {
			p = t.Cwd
		}
		if usefulFolder(p, home) {
			return checkoutRoot(ctx, p, home)
		}
		// If the first terminal has not left home yet, a later terminal in
		// the same space can provide a valid local path. Never propose home.
	}
	if usefulFolder(s.Folder, home) {
		return checkoutRoot(ctx, s.Folder, home)
	}
	return ""
}
func snapshotFolders(ctx context.Context, s coreSnapshot, app []appSpace, home string) []Folder {
	byID := map[string]coreSpace{}
	for _, d := range s.doc.Spaces {
		if d.local() && d.ID != "" {
			byID[d.ID] = d
		}
	}
	spaces := s.doc.Spaces
	if app != nil {
		spaces = nil
		for _, a := range app {
			// Only spaces in the selected Core document are proven. A pending
			// adoption may appear in the App a moment before the doc commits.
			d, ok := byID[a.ID]
			if !ok {
				continue
			}
			if strings.TrimSpace(a.Name) != "" {
				d.Name = a.Name
			}
			spaces = append(spaces, d)
		}
	}
	var out []Folder
	for _, d := range spaces {
		if ctx.Err() != nil {
			break
		}
		if !d.local() {
			continue
		}
		var addresses []string
		var panels []string
		for _, t := range d.Tabs {
			t.Root.addresses(&addresses)
			label := strings.TrimSpace(t.Name)
			var names []string
			t.Root.names(&names)
			if len(names) == 0 && label != "" && !slices.Contains(panels, label) {
				panels = append(panels, label)
			}
			for _, n := range names {
				if label != "" && label != n {
					n = label + " / " + n
				}
				if !slices.Contains(panels, n) {
					panels = append(panels, n)
				}
			}
		}
		// The raw doc can have only a tab's starting folder. App addresses
		// are the ordered live window metadata, when available.
		if app != nil {
			for _, a := range app {
				if a.ID == d.ID {
					var live []string
					for _, t := range a.Tabs {
						for _, p := range t.Terminals {
							if localAddress(p.Terminal) {
								live = append(live, p.Terminal)
							}
						}
					}
					if len(live) > 0 {
						addresses = live
					}
					break
				}
			}
		}
		p := chooseFolder(ctx, d, addresses, s.terminals, home)
		if p == "" {
			continue
		}
		name := strings.TrimSpace(d.Name)
		if name == "" || name == "~" {
			name = filepath.Base(p)
		}
		out = append(out, Folder{Path: p, Name: name, Panels: panels})
	}
	return out
}

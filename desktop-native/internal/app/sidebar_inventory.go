package app

import (
	"context"
	"encoding/json"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	inv "github.com/yetone/alma/desktop-native/internal/projectinventory"
	"github.com/yetone/alma/desktop-native/internal/sidecar"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

type projectBranch struct {
	ID, Root, Label, Path string
	Main                  bool
}
type projectDiscovery struct {
	picker               projectPicker
	busy, again, visible bool
	next                 time.Time
	client               *api.Client
	branches             map[string]projectBranch // ID -> read-only Git metadata, never workspace ownership
	closed               map[string]bool
}

func localProjectAPI(c *api.Client) bool {
	if c == nil || c.Remote || runtime.GOOS == "js" || runtime.GOOS == "android" || runtime.GOOS == "ios" || os.Getenv("ALMA_LITE") == "0" {
		return false
	}
	u, e := url.Parse(c.Base)
	if e != nil || u.Scheme != "http" && u.Scheme != "https" {
		return false
	}
	return strings.EqualFold(u.Hostname(), "localhost") || net.ParseIP(u.Hostname()).IsLoopback()
}
func (a *App) discoverProjects(force bool) {
	d := &a.sb.discovery
	c := a.client
	if !localProjectAPI(c) || a.rcRemote() {
		if len(d.branches) > 0 || d.picker.loaded {
			d.picker = projectPicker{}
			d.branches = nil
			a.sbTouch()
		}
		return
	}
	if d.client != c {
		d.client = c
		d.picker = projectPicker{}
		d.next = time.Time{}
		d.branches = nil
	}
	if d.busy {
		d.again = d.again || force
		return
	}
	if !force && time.Now().Before(d.next) {
		return
	}
	d.busy = true
	d.next = time.Now().Add(30 * time.Second)
	rows := append([]api.Workspace(nil), a.sb.workspaces...)
	go func() {
		ctx, cancel := context.WithTimeout(a.ctx, 15*time.Second)
		defer cancel()
		home := sidecar.Gd1DataDir()
		prefs := loadProjectPrefs(home)
		folders := inv.HerdrFolders()
		offers := projectOffers(ctx, rows, folders)
		herdrNames := map[string]string{}
		for _, f := range folders {
			if k := inv.Key(f.Path); k != "" && strings.TrimSpace(f.Name) != "" {
				herdrNames[k] = f.Name
			}
		}
		branches, added := discoverLocal(ctx, rows, filepath.Join(home, "project-imports-v1.json"), c.CreateWorkspace, prefs.blocked(), herdrNames)
		a.update(func() {
			d.busy = false
			if a.client != c {
				if d.again {
					d.again = false
					a.discoverProjects(false)
				}
				return
			}
			d.picker.offers = offers
			if d.picker.open {
				for _, o := range offers {
					if _, ok := d.picker.checked[o.key]; !ok {
						d.picker.checked[o.key] = !d.picker.prefs.Skip[o.key] && !d.picker.prefs.Imported[o.key]
					}
				}
			}
			if !d.picker.loaded {
				d.picker.prefs = prefs
				d.picker.loaded = true
			}
			d.branches = branches
			a.sb.proj.rev++
			a.sbTouch()
			if added {
				a.sbFetchWorkspaces()
			}
			if d.again {
				d.again = false
				a.discoverProjects(true)
			}
		})
	}()
}

// Check the stable workspace IDs first, including archives. The private ledger
// prevents a project the user removed from being silently imported on restart.
func discoverLocal(ctx context.Context, rows []api.Workspace, ledger string, create func(context.Context, string, string) (*api.Workspace, error), skip map[string]bool, herdrNames ...map[string]string) (map[string]projectBranch, bool) {
	var names map[string]string
	if len(herdrNames) > 0 {
		names = herdrNames[0]
	}
	seen := map[string]bool{}
	old, err := os.ReadFile(ledger)
	writable := os.IsNotExist(err) || err == nil
	if err == nil && (json.Unmarshal(old, &seen) != nil || seen == nil) {
		writable = false
		seen = map[string]bool{}
	}
	byPath := map[string]api.Workspace{}
	var roots []inv.Folder
	for _, w := range rows {
		if w.RemoteHostID != nil {
			continue
		}
		k := inv.Key(w.Path)
		if k == "" {
			continue
		}
		byPath[k] = w
		if w.ArchivedAt == nil && !w.IsTemporary && !w.IsDefault && (w.ShowInList || w.IsWorktree) {
			roots = append(roots, inv.Folder{Path: w.Path})
		}
	}
	snap := inv.Scan(ctx, roots, nil)
	added, dirty := false, false
	for _, f := range snap.Folders {
		if ctx.Err() != nil {
			break
		}
		k := inv.Key(f.Path)
		w, exists := byPath[k]
		wt, isWT := snap.Trees[k]
		isChild := isWT && !wt.Main
		if isChild {
			rk := inv.Key(wt.Root)
			r, hasRoot := byPath[rk]
			// Do not resurrect the children of a removed, skipped, or archived primary project.
			if hasRoot && r.ArchivedAt != nil || !hasRoot && (seen[rk] || skip[rk]) {
				continue
			}
			// When the primary project is imported and active, automatically include
			// its child worktrees even if they were previously unchecked in the old picker.
			if !exists && skip[k] && (!hasRoot || r.ArchivedAt != nil) {
				continue
			}
		} else if !exists && skip[k] {
			continue
		}
		if !exists && !seen[k] && writable {
			made, e := create(ctx, f.Path, f.Name)
			if e != nil || made == nil || made.ID == "" {
				continue
			}
			byPath[k] = *made
			added = true
		} else if exists && (w.ArchivedAt != nil || w.IsTemporary) {
			continue
		}
		if !seen[k] {
			seen[k] = true
			dirty = true
		}
	}
	if writable && dirty {
		saveSeen(ledger, seen)
	}
	branches := map[string]projectBranch{}
	for k, wt := range snap.Trees {
		w, ok := byPath[k]
		r, has := byPath[inv.Key(wt.Root)]
		if !ok || !has || w.IsTemporary || r.IsTemporary || r.ArchivedAt != nil || w.ArchivedAt != nil {
			continue
		}
		branches[w.ID] = projectBranch{w.ID, r.ID, checkoutLabel(wt, w, r, names), w.Path, wt.Main}
	}
	return branches, added
}

func checkoutLabel(wt inv.Checkout, w, root api.Workspace, herdrNames map[string]string) string {
	base := filepath.Base(wt.Path)
	pick := func(name string) string {
		name = strings.TrimSpace(name)
		if name == "" || name == "~" || name == base {
			return ""
		}
		if wt.Main && (name == root.Name || name == filepath.Base(root.Path)) {
			return ""
		}
		return name
	}
	if name := pick(herdrNames[inv.Key(wt.Path)]); name != "" {
		return name
	}
	if !wt.Main {
		if name := pick(w.Name); name != "" {
			return name
		}
	}
	return wt.Branch
}
func saveSeen(path string, seen map[string]bool) {
	b, e := json.Marshal(seen)
	if e != nil {
		return
	}
	if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		return
	}
	f, e := os.CreateTemp(filepath.Dir(path), ".project-imports-*")
	if e != nil {
		return
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	ce := f.Close()
	if e == nil && ce == nil {
		_ = os.Rename(f.Name(), path)
	}
}
func (a *App) treeBranches(ws map[string]*api.Workspace) map[string][]projectBranch {
	groups := map[string][]projectBranch{}
	for _, b := range a.sb.discovery.branches {
		w := ws[b.ID]
		root := ws[b.Root]
		if w != nil && root != nil && !a.projectHidden(w.ID) && w.ArchivedAt == nil && root.ArchivedAt == nil {
			groups[b.Root] = append(groups[b.Root], b)
		}
	}
	for _, rows := range groups {
		sort.Slice(rows, func(i, j int) bool {
			if rows[i].Main != rows[j].Main {
				return rows[i].Main
			}
			if rows[i].Label != rows[j].Label {
				return rows[i].Label < rows[j].Label
			}
			return rows[i].Path < rows[j].Path
		})
	}
	return groups
}

// Worktrees own their chats. A checkout is a view over its existing workspace,
// not an Alma-managed worktree: ordinary removal must not delete Git files.
func (a *App) appendCheckoutRows(items []sbProjItem, gi int, root string, branches []projectBranch, threads []int, recentN int, row func(int, int, int) sbProjItem) []sbProjItem {
	s := &a.sb
	members := map[string][]int{}
	for _, ti := range threads {
		id := root
		if w := a.sbThread(ti).WorkspaceID; w != nil {
			if b, ok := s.discovery.branches[*w]; ok && b.Root == root {
				id = *w
			}
		}
		members[id] = append(members[id], ti)
	}
	for _, b := range branches {
		items = append(items, sbProjItem{key: sbProjItemKey{sbPKCheckout, b.ID}, kind: sbPKCheckout, g: gi, branch: b})
		marks := map[int]sbNestMark{}
		list := members[b.ID][:0]
		for _, fr := range a.sbExpandTree(members[b.ID], true, false) {
			if fr.kind == lgFlatThread {
				list = append(list, fr.rowIdx)
				marks[fr.rowIdx] = sbNestMark{depth: fr.depth, kids: fr.kids, isLgLeaf: fr.isLeaf, lgLeaf: fr.leaf}
			}
		}
		nrow := func(ti, k int) sbProjItem { it := row(gi, ti, k); it.branch = b; it.nest = marks[ti]; return it }
		if s.discovery.closed[b.ID] {
			for k, ti := range list {
				if a.sbThread(ti).ID == a.current {
					items = append(items, nrow(ti, k))
					break
				}
			}
			continue
		}
		start := len(items)
		key := "wt:" + b.ID
		items = a.sbProjEmitGrouped(items, gi, key, b.ID, list, recentN, s.projRevealed[key], nrow)
		for i := start; i < len(items); i++ {
			items[i].branch = b
		}
	}
	return items
}
func (a *App) sbWorktreeView(c *ui.Context, p *theme.Palette, it *sbProjItem) {
	b := it.branch
	d := &a.sb.discovery
	label := b.Label
	if b.Main {
		label += " · " + i18n.T("sidebar.project.primaryCheckout", "primary")
	}
	active := false
	if t := a.threadByID(a.current); t != nil && t.WorkspaceID != nil {
		active = *t.WorkspaceID == b.ID
	}
	ui.Row(c.Key(it.key)).Padding(0, 6, 0, sbNavSubInset).Height(26).AlignItems(ui.Center).Gap(3).Children(func() {
		row := ui.ButtonBase(c.Key("checkout")).Grow(1).MinWidth(0).Height(24).Radius(radiusMd).Padding(0, 5).Gap(5).Justify(ui.Start).AlignItems(ui.Center).Label(label).Tooltip(b.Path)
		if active || row.Hovered() {
			row.Background(sbHoverFill(p))
		}
		row.Children(func() {
			icon := sbIChevronDown
			if d.closed[b.ID] {
				icon = sbIChevronRight
			}
			ui.Icon(c, icon).Size(10, 10).Shrink(0).TextColor(p.MutedForeground)
			ui.Text(c, label).FontSize(12).MaxLines(1).Ellipsis("…").TextColor(p.Foreground)
		})
		if row.RightClicked() {
			rect := row.Bounds()
			x, y, _ := row.PointerPosition()
			a.sb.wsMenu = &sbWsMenuState{wsID: b.ID, x: rect.X + x, y: rect.Y + y}
		}
		if row.Clicked() {
			if d.closed == nil {
				d.closed = map[string]bool{}
			}
			d.closed[b.ID] = !d.closed[b.ID]
			a.sb.proj.rev++
		}
		add := ui.ButtonBase(c.Key("checkout-new")).Size(20, 20).Radius(radiusMd).AlignItems(ui.Center).Justify(ui.Center).Label(i18n.T("sidebar.contextMenu.newThreadInProject", "New chat in {{name}}", "name", b.Label)).Tooltip(b.Path)
		if add.Hovered() {
			add.Background(sbHoverFill(p))
		}
		add.Children(func() { ui.Icon(c, sbIPlus).Size(12, 12).TextColor(p.MutedForeground) })
		if add.Clicked() {
			delete(d.closed, b.ID)
			a.sbNewThreadIn(b.ID)
		}
	})
}

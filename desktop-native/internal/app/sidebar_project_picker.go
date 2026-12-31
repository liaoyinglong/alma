package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	inv "github.com/yetone/alma/desktop-native/internal/projectinventory"
	"github.com/yetone/alma/desktop-native/internal/sidecar"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

type projectOffer struct {
	key, root, title, path string
	child                  bool
	children               []projectOffer
}
type projectPrefs struct{ Skip, Archived, Imported map[string]bool }
type projectPicker struct {
	loaded, open, saving bool
	pres                 presence
	prefs                projectPrefs
	offers               []projectOffer
	checked, expanded    map[string]bool
	query, lastQuery     string
	scroll               ui.ScrollState
	archivedOpen         bool
	archivedPres         presence
}

func loadProjectPrefs(home string) projectPrefs {
	p := projectPrefs{}
	f, e := os.ReadFile(filepath.Join(home, "project-picker-v1.json"))
	if e == nil {
		_ = json.Unmarshal(f, &p)
	}
	if p.Skip == nil {
		p.Skip = map[string]bool{}
	}
	if p.Archived == nil {
		p.Archived = map[string]bool{}
	}
	if p.Imported == nil {
		p.Imported = map[string]bool{}
	}
	return p
}
func (p projectPrefs) blocked() map[string]bool {
	out := map[string]bool{}
	for _, m := range []map[string]bool{p.Skip, p.Imported} {
		for k, v := range m {
			if v {
				out[k] = true
			}
		}
	}
	return out
}
func persistProjectPrefs(p projectPrefs) error {
	home := sidecar.Gd1DataDir()
	if home == "" {
		return errors.New("Alma data folder unavailable")
	}
	if e := os.MkdirAll(home, 0700); e != nil {
		return e
	}
	b, e := json.Marshal(p)
	if e != nil {
		return e
	}
	f, e := os.CreateTemp(home, ".project-picker-")
	if e != nil {
		return e
	}
	defer os.Remove(f.Name())
	_, e = f.Write(b)
	ce := f.Close()
	if e != nil {
		return e
	}
	if ce != nil {
		return ce
	}
	return os.Rename(f.Name(), filepath.Join(home, "project-picker-v1.json"))
}
func projectOffers(ctx context.Context, rows []api.Workspace, open []inv.Folder) []projectOffer {
	existing := map[string]bool{}
	for _, w := range rows {
		if w.RemoteHostID == nil {
			existing[inv.Key(w.Path)] = true
		}
	}
	snap := inv.Scan(ctx, nil, open)
	roots := map[string]*projectOffer{}
	var rootKeys []string
	var children []projectOffer
	for _, f := range snap.Folders {
		k := inv.Key(f.Path)
		if existing[k] {
			continue
		}
		o := projectOffer{key: k, root: k, title: f.Name, path: f.Path}
		if b, ok := snap.Trees[k]; ok {
			o.root = inv.Key(b.Root)
			o.child = !b.Main
			if o.child && (o.title == "" || o.title == "~" || o.title == filepath.Base(f.Path)) {
				o.title = b.Branch
			}
		}
		if o.child {
			// Children of an already-imported main repo are managed automatically
			// with their main workspace rather than shown orphaned under another repo.
			if existing[o.root] {
				continue
			}
			children = append(children, o)
			continue
		}
		cp := o
		roots[k] = &cp
		rootKeys = append(rootKeys, k)
	}
	for _, ch := range children {
		if parent, ok := roots[ch.root]; ok {
			parent.children = append(parent.children, ch)
		} else {
			ch.child = false
			cp := ch
			roots[ch.key] = &cp
			rootKeys = append(rootKeys, ch.key)
		}
	}
	out := make([]projectOffer, 0, len(rootKeys))
	for _, k := range rootKeys {
		o := *roots[k]
		sort.SliceStable(o.children, func(i, j int) bool {
			if o.children[i].title != o.children[j].title {
				return o.children[i].title < o.children[j].title
			}
			return o.children[i].path < o.children[j].path
		})
		out = append(out, o)
	}
	sort.SliceStable(out, func(i, j int) bool {
		a, b := out[i], out[j]
		if a.root != b.root {
			return a.root < b.root
		}
		return a.title < b.title
	})
	return out
}
func (a *App) projectHidden(id string) bool {
	d := &a.sb.discovery
	if len(d.picker.prefs.Archived) == 0 {
		return false
	}
	for n := 0; n < 16 && id != ""; n++ {
		if d.picker.prefs.Archived[id] {
			return true
		}
		if b, ok := d.branches[id]; ok && b.Root != id {
			id = b.Root
			continue
		}
		w := a.sbWorkspace(id)
		if w == nil || w.ParentWorkspaceID == nil {
			break
		}
		id = *w.ParentWorkspaceID
	}
	return false
}
func (a *App) archiveProject(id string, hide bool) {
	d := &a.sb.discovery.picker
	if d.prefs.Archived == nil {
		d.prefs.Archived = map[string]bool{}
	}
	old := d.prefs.Archived[id]
	if hide {
		d.prefs.Archived[id] = true
	} else {
		delete(d.prefs.Archived, id)
	}
	if e := persistProjectPrefs(d.prefs); e != nil {
		d.prefs.Archived[id] = old
		a.showError(e.Error())
		return
	}
	a.sb.proj.rev++
	a.sbTouch()
}

// pruneProjectOffers also checks the current sidebar snapshot. Discovery can
// finish just before a manual or automatic worktree import has refreshed it.
func pruneProjectOffers(rows []api.Workspace, offers []projectOffer) []projectOffer {
	existing := map[string]bool{}
	for _, w := range rows {
		if w.RemoteHostID == nil {
			existing[inv.Key(w.Path)] = true
		}
	}
	var out []projectOffer
	for _, o := range offers {
		if existing[o.key] || o.root != o.key && existing[o.root] {
			continue
		}
		kids := o.children
		o.children = nil
		for _, ch := range kids {
			if !existing[ch.key] {
				o.children = append(o.children, ch)
			}
		}
		out = append(out, o)
	}
	return out
}

func (d *projectPicker) syncChecked() {
	if d.checked == nil {
		d.checked = map[string]bool{}
	}
	for _, o := range d.offers {
		if _, ok := d.checked[o.key]; !ok {
			d.checked[o.key] = !d.prefs.Skip[o.key] && !d.prefs.Imported[o.key]
		}
	}
}

// selected counts actual workspace folders, not just repository roots.
// Children inherit the root checkbox even when collapsed or filtered out.
func (d *projectPicker) selected() int {
	n := 0
	for _, o := range d.offers {
		if d.checked[o.key] {
			n += 1 + len(o.children)
		}
	}
	return n
}

func (a *App) openProjectPicker() {
	// Establish the discovery client before opening; switching clients can
	// reset the picker. The manual-folder action remains available while it
	// scans, even when Herdr isn't installed.
	if !localProjectAPI(a.client) || a.rcRemote() {
		return
	}
	a.discoverProjects(a.sb.discovery.client != a.client || !a.sb.discovery.picker.loaded)
	p := &a.sb.discovery.picker
	if p.saving {
		return
	}
	p.offers = pruneProjectOffers(a.sb.workspaces, p.offers)
	p.checked = map[string]bool{}
	p.expanded = map[string]bool{}
	p.query, p.lastQuery = "", ""
	p.scroll = ui.ScrollState{}
	p.syncChecked()
	p.open = true
}

func projectMatches(o projectOffer, query string) bool {
	haystack := strings.ToLower(strings.ReplaceAll(o.title+" "+o.path, "\\", "/"))
	for _, word := range strings.Fields(strings.ToLower(strings.ReplaceAll(query, "\\", "/"))) {
		if !strings.Contains(haystack, word) {
			return false
		}
	}
	return true
}

type projectPickRow struct {
	offer    projectOffer
	children []projectOffer
	expanded bool
}

func (d *projectPicker) visibleRows() []projectPickRow {
	var rows []projectPickRow
	searching := strings.TrimSpace(d.query) != ""
	for _, o := range d.offers {
		matches := projectMatches(o, d.query)
		var children []projectOffer
		for _, ch := range o.children {
			if matches || projectMatches(ch, d.query) {
				children = append(children, ch)
			}
		}
		if !matches && len(children) == 0 {
			continue
		}
		rows = append(rows, projectPickRow{o, children, d.expanded[o.key] || searching})
	}
	return rows
}

// Keep an informative but short path beside the name. The row's tooltip
// always carries the exact original path, which never changes in the import.
func projectPathHint(raw, home string) string {
	path := strings.ReplaceAll(raw, "\\", "/")
	home = strings.TrimRight(strings.ReplaceAll(home, "\\", "/"), "/")
	prefix := ""
	onWindows := len(path) >= 2 && path[1] == ':'
	cmpPath, cmpHome := path, home
	if onWindows {
		cmpPath, cmpHome = strings.ToLower(path), strings.ToLower(home)
	}
	if home != "" && (cmpPath == cmpHome || strings.HasPrefix(cmpPath, cmpHome+"/")) {
		prefix, path = "~/", strings.TrimPrefix(path[len(home):], "/")
	} else if onWindows {
		prefix, path = path[:2]+"/", strings.TrimLeft(path[2:], "/")
	} else if strings.HasPrefix(path, "//") {
		prefix, path = "//", strings.TrimLeft(path, "/")
	} else if strings.HasPrefix(path, "/") {
		prefix, path = "/", strings.TrimLeft(path, "/")
	}
	parts := strings.Split(strings.TrimRight(path, "/"), "/")
	if len(parts) > 3 {
		path = "…/" + strings.Join(parts[len(parts)-2:], "/")
	}
	if path == "" {
		if prefix == "~/" {
			return "~"
		}
		return prefix
	}
	return strings.TrimSuffix(prefix+path, "/")
}

func projectChildHint(root, child, home string) string {
	// A sibling checkout often shares the parent's directory; showing
	// ../checkout avoids printing that long path again for each worktree.
	root = filepath.FromSlash(strings.ReplaceAll(root, "\\", "/"))
	childPath := filepath.FromSlash(strings.ReplaceAll(child, "\\", "/"))
	if rel, err := filepath.Rel(root, childPath); err == nil {
		rel = filepath.ToSlash(rel)
		if rel != "." && rel != ".." && !strings.HasPrefix(rel, "../../") {
			return rel
		}
	}
	return projectPathHint(child, home)
}

func projectAddLabel(n int) string {
	if n == 1 {
		return "Add 1 project"
	}
	return fmt.Sprintf("Add %d projects", n)
}

// A compact top-aligned native overlay, styled with the active palette.
// Unlike the old generic import dialog it doesn't reserve a large header,
// oversized action bar, or an empty 400px body for a handful of results.
func projectPickPanel(c *ui.Context, p *theme.Palette, key string, open bool, pres *presence, height float32, close func(), content func()) {
	if !pres.shown(open) {
		return
	}
	ww, wh := c.Size()
	ui.Overlay(c, func() {
		root := ui.Box(c.Key(key)).Absolute().Left(0).Top(0).Right(0).Bottom(0)
		if open {
			root.Modal()
		} else {
			root.PassThrough()
		}
		v := pres.progress(root, open, dialogDuration, cssEaseOut)
		if open && root.OverlayShortcut(0, ui.KeyEscape) {
			close()
		}
		root.Children(func() {
			back := ui.Box(c).Absolute().Left(0).Top(0).Right(0).Bottom(0)
			dnFrostFade(back, v, 1, ui.RGBA(0, 0, 0, 0.18))
			if open && back.Clicked() {
				close()
			}
			w, h := min(float32(486), ww-20), min(height, wh-24)
			top := max(float32(12), min(float32(52), (wh-h)/2))
			panel := ui.Column(c.Key("panel")).Absolute().Left((ww-w)/2).Top(top).
				Width(w).Height(h).Radius(radiusXl).Border(1, p.Border).Background(p.Popover).
				TextColor(p.PopoverForeground).Shadow(n1DlgShadow(p.Dark, p.CardShadow)).Clip()
			panel.TransformOrigin(0.5, 0)
			pres.dialogPanel(panel, open)
			panel.Children(content)
		})
	})
}

func projectPickText(c *ui.Context, p *theme.Palette, label, tip string, disabled bool) ui.Element {
	b := ui.ButtonBase(c).Height(23).PaddingX(6).Radius(radiusMd).AlignItems(ui.Center).
		Disabled(disabled).Label(label).Tooltip(tip).Shrink(0)
	fg := p.MutedForeground
	if b.Hovered() && !disabled {
		b.Background(p.Muted)
		fg = p.Foreground
	}
	return b.Children(func() {
		ui.Text(c, label).FontSize(11.5).TextColor(fg).NoWrap()
	})
}

func projectPickCheck(c *ui.Context, p *theme.Palette, on bool) {
	b := ui.Box(c).Size(14, 14).Radius(4).Border(1, p.MutedForeground.Alpha(0.65)).Shrink(0).
		Justify(ui.Center).AlignItems(ui.Center)
	if on {
		b.Background(p.Muted).BorderColor(p.MutedForeground)
		b.Children(func() { ui.Icon(c, siCheck).Size(11, 11).TextColor(p.Foreground) })
	}
}

func projectPickOfferRow(c *ui.Context, p *theme.Palette, d *projectPicker, row projectPickRow, home string) {
	o := row.offer
	on := d.checked[o.key]
	ui.Row(c.Key("root:" + o.key)).Height(34).AlignItems(ui.Center).Gap(3).Children(func() {
		if len(o.children) > 0 {
			label, icon := "Expand "+o.title+" worktrees", sbIChevronRight
			if row.expanded {
				label, icon = "Collapse "+o.title+" worktrees", luChevronDown
			}
			b := pjIconBtn(c.Key("expand"), p, icon, 12, label, d.saving || strings.TrimSpace(d.query) != "")
			if b.Clicked() && !d.saving && strings.TrimSpace(d.query) == "" {
				d.expanded[o.key] = !d.expanded[o.key]
			}
		} else {
			ui.Box(c).Width(19.5).Shrink(0)
		}
		b := ui.ButtonBase(c.Key("select")).Grow(1).MinWidth(0).Height(32).Radius(radiusMd).
			PaddingX(6).AlignItems(ui.Center).Gap(6).Label(o.title).Tooltip(o.path).Role(ui.RoleCheckBox).Checked(on).Disabled(d.saving)
		if b.Hovered() {
			b.Background(p.Muted)
		}
		b.Children(func() {
			projectPickCheck(c, p, on)
			ui.Icon(c, luFolder).Size(13, 13).TextColor(p.MutedForeground).Shrink(0)
			ui.Text(c, o.title).FontSize(12.5).FontWeight(500).TextColor(p.Foreground).MaxLines(1).Ellipsis("…").Shrink(1).MinWidth(0)
			ui.Text(c, projectPathHint(o.path, home)).FontSize(11).TextColor(p.MutedForeground).
				MaxLines(1).Ellipsis("…").Grow(1).MinWidth(0).TextAlign(ui.End)
			if n := len(o.children); n > 0 {
				label := fmt.Sprintf("%d worktrees", n)
				if n == 1 {
					label = "1 worktree"
				}
				ui.Text(c, label).FontSize(11).TextColor(p.MutedForeground).
					NoWrap().Shrink(0).Tooltip(label + " included with " + o.title)
			}
		})
		if b.Clicked() && !d.saving {
			d.checked[o.key] = !on
		}
	})
	if row.expanded {
		for _, ch := range row.children {
			ui.Row(c.Key("child:" + ch.key)).Height(29).PaddingStart(45).PaddingEnd(6).Gap(6).AlignItems(ui.Center).
				Tooltip(ch.path + " · included with " + o.title).Children(func() {
				ui.Icon(c, luGitBranch).Size(12, 12).TextColor(p.MutedForeground).Shrink(0)
				ui.Text(c, ch.title).FontSize(12).TextColor(p.Foreground).MaxLines(1).Ellipsis("…").Shrink(1).MinWidth(0)
				ui.Text(c, projectChildHint(o.path, ch.path, home)).FontSize(11).TextColor(p.MutedForeground).
					MaxLines(1).Ellipsis("…").Grow(1).MinWidth(0).TextAlign(ui.End)
				if on {
					ui.Icon(c, siCheck).Size(11, 11).TextColor(p.MutedForeground).Shrink(0)
				}
			})
		}
	}
}

func (a *App) projectPickerDialog(c *ui.Context, p *theme.Palette) {
	d := &a.sb.discovery.picker
	if !localProjectAPI(a.client) || a.rcRemote() {
		d.open, d.archivedOpen = false, false
	}
	if !d.open && !d.pres.was && !d.pres.leaving {
		return
	}
	if d.lastQuery != d.query {
		d.scroll.Y = 0
		d.lastQuery = d.query
	}
	rows := d.visibleRows()
	rowH := float32(0)
	for _, row := range rows {
		rowH += 34
		if row.expanded {
			rowH += 29 * float32(len(row.children))
		}
	}
	// A few projects are truly compact; many projects use the same scroll
	// region rather than making the dialog occupy the whole window.
	height := 129 + min(float32(270), max(float32(42), rowH+6))
	home, _ := os.UserHomeDir()
	close := func() {
		if !d.saving {
			d.open = false
		}
	}
	add := func() {
		if d.open && !d.saving && d.selected() > 0 {
			a.applyProjectSelection()
		}
	}
	projectPickPanel(c, p, "project-quick-pick", d.open, &d.pres, height, close, func() {
		ui.Row(c.Key("title")).Height(31).PaddingX(10).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Text(c, i18n.T("workspace.addWorkspace", "Add project")).FontSize(13).FontWeight(600).TextColor(p.Foreground)
			ui.Spacer(c)
			if pjIconBtn(c.Key("close"), p, sbIX, 13, "Close project picker", d.saving).Clicked() {
				close()
			}
		})
		ui.Row(c.Key("searchbar")).Padding(0, 10, 3, 10).Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
			previous := d.query
			ui.Box(c).Grow(1).MinWidth(0).Height(29).Children(func() {
				in := g4Input(c.Key("project-search"), p, &d.query, "Search projects…").
					Height(29).FillWidth().Padding(3, 8, 3, 27).Label("Search projects").Disabled(d.saving)
				if d.open {
					in.AutoFocus()
				}
				ui.Icon(c, siSKSearch).Size(13, 13).TextColor(p.MutedForeground).Absolute().Left(8).Top(8)
			})
			if previous != d.query {
				d.scroll.Y = 0
				c.AnimationFrame()
			}
			busy := a.sb.discovery.busy
			if busy {
				ui.Box(c.Key("refreshing")).Size(25, 25).Justify(ui.Center).AlignItems(ui.Center).Tooltip("Discovering projects").Children(func() { pjSpinner(c, 13, p.MutedForeground) })
			} else if pjIconBtn(c.Key("refresh"), p, cmpRefreshCw, 13, "Refresh projects", d.saving).Clicked() {
				a.discoverProjects(true)
			}
		})
		ui.Row(c.Key("discovery-label")).Height(24).PaddingX(10).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Text(c, fmt.Sprintf("Herdr · %d", len(rows))).FontSize(11.5).TextColor(p.MutedForeground).NoWrap()
			ui.Spacer(c)
			if projectPickText(c.Key("all"), p, "Select all", "Select all discovered projects", d.saving || len(d.offers) == 0).Clicked() {
				for _, o := range d.offers {
					d.checked[o.key] = true
				}
			}
			if projectPickText(c.Key("none"), p, "Select none", "Clear project selection", d.saving || d.selected() == 0).Clicked() {
				for _, o := range d.offers {
					d.checked[o.key] = false
				}
			}
		})
		ui.Scroll(c.Key("project-results")).Grow(1).MinHeight(0).FillWidth().TrackScroll(&d.scroll).Children(func() {
			ui.Column(c).Padding(2, 7, 4, 7).Children(func() {
				if len(rows) == 0 {
					label := "No new projects found"
					if a.sb.discovery.busy {
						label = "Discovering local projects…"
					} else if strings.TrimSpace(d.query) != "" {
						label = "No matching projects"
					}
					ui.Text(c, label).FontSize(12).TextColor(p.MutedForeground).TextAlign(ui.Center).Padding(12, 2)
				}
				for _, row := range rows {
					projectPickOfferRow(c.Key(row.offer.key), p, d, row, home)
				}
			})
		})
		ui.Row(c.Key("footer")).Height(38).PaddingX(8).BorderWidth(1, 0, 0, 0).BorderColor(p.Border).
			Gap(4).AlignItems(ui.Center).Shrink(0).Children(func() {
			if mgBtn(c.Key("folder"), p, btnOpt{V: btnGhost, Sm: true, Icon: luFolder, Label: "Open folder…", Disabled: d.saving}).Clicked() && !d.saving {
				// Use the existing OS folder picker. A cancel returns to this
				// chooser with the same search, selection and expansion.
				d.open = false
				client := a.client
				a.sbAddProjectFolder(func() {
					if a.client == client && localProjectAPI(client) && !a.rcRemote() {
						d.open = true
					}
				})
			}
			ui.Spacer(c)
			n := d.selected()
			ui.Text(c, fmt.Sprintf("%d selected", n)).FontSize(11).TextColor(p.MutedForeground).
				MaxLines(1).Ellipsis("…").Shrink(1).MinWidth(0)
			label := projectAddLabel(n)
			if d.saving {
				label = "Adding…"
			}
			if mgBtn(c.Key("add"), p, btnOpt{V: btnPrimary, Sm: true, Label: label, Disabled: d.saving || n == 0, Spin: d.saving}).Shrink(0).Clicked() {
				add()
			}
		})
	})
}

// Hidden projects stay in their own recovery entry; the Add project picker
// never mixes restoration of history with importing new folders.
func (a *App) archivedProjects() []api.Workspace {
	var rows []api.Workspace
	for _, w := range a.sb.workspaces {
		if w.RemoteHostID == nil && a.sb.discovery.picker.prefs.Archived[w.ID] {
			rows = append(rows, w)
		}
	}
	return rows
}

func (a *App) archivedProjectsRow(c *ui.Context, p *theme.Palette) {
	label := fmt.Sprintf("Archived projects (%d)", len(a.archivedProjects()))
	b := sbHeadRow(ui.ButtonBase(c.Key("project-archived"))).PaddingStart(sbHeadIconX).Label(label)
	if b.Hovered() {
		b.Background(sbHoverFill(p))
	}
	b.Children(func() {
		w := sbHeadIconW()
		ui.Box(c).Size(w, w).Shrink(0).MarginEnd(sbHeadNameX() - sbHeadIconX - w).Justify(ui.Center).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, sbIArchive).Size(sbHeadGlyph, sbHeadGlyph).TextColor(p.MutedForeground)
		})
		ui.Text(c, label).Shrink(1).MinWidth(0).TextAlign(ui.Start).FontSize(sbProjHeaderFs).TextColor(p.MutedForeground).MaxLines(1).Ellipsis("…")
		ui.Spacer(c)
	})
	if b.Clicked() {
		a.sb.discovery.picker.archivedOpen = true
	}
}

func (a *App) archivedProjectsDialog(c *ui.Context, p *theme.Palette) {
	d := &a.sb.discovery.picker
	if !d.archivedOpen && !d.archivedPres.was && !d.archivedPres.leaving {
		return
	}
	rows := a.archivedProjects()
	home, _ := os.UserHomeDir()
	close := func() { d.archivedOpen = false }
	projectPickPanel(c, p, "archived-project-picker", d.archivedOpen, &d.archivedPres,
		48+min(float32(260), max(float32(42), 36*float32(len(rows)))), close, func() {
			ui.Row(c).Height(33).PaddingX(10).AlignItems(ui.Center).Shrink(0).Children(func() {
				ui.Text(c, "Archived projects").FontSize(13).FontWeight(600).TextColor(p.Foreground)
				ui.Spacer(c)
				if pjIconBtn(c.Key("close"), p, sbIX, 13, "Close archived projects", false).Clicked() {
					close()
				}
			})
			ui.Scroll(c.Key("archived-list")).Grow(1).MinHeight(0).Children(func() {
				ui.Column(c).Padding(2, 10, 5, 10).Children(func() {
					if len(rows) == 0 {
						pjCaption(c, p, "No archived projects")
					}
					for _, w := range rows {
						ui.Row(c.Key(w.ID)).Height(36).AlignItems(ui.Center).Gap(6).Tooltip(w.Path).Children(func() {
							ui.Icon(c, luFolder).Size(13, 13).TextColor(p.MutedForeground).Shrink(0)
							ui.Text(c, w.Name).FontSize(12.5).TextColor(p.Foreground).MaxLines(1).Ellipsis("…").Shrink(1).MinWidth(0)
							ui.Text(c, projectPathHint(w.Path, home)).FontSize(11).TextColor(p.MutedForeground).MaxLines(1).Ellipsis("…").Grow(1).MinWidth(0)
							if projectPickText(c.Key("restore"), p, "Restore "+w.Name, "Restore to sidebar", false).Clicked() {
								a.archiveProject(w.ID, false)
								if len(rows) == 1 && !d.prefs.Archived[w.ID] {
									close()
								}
							}
						})
					}
				})
			})
		})
}

func (a *App) applyProjectSelection() {
	d := &a.sb.discovery.picker
	c := a.client
	if !localProjectAPI(c) || a.rcRemote() || d.saving {
		return
	}
	d.offers = pruneProjectOffers(a.sb.workspaces, d.offers)
	if d.selected() == 0 {
		return
	}
	if d.prefs.Skip == nil {
		d.prefs.Skip = map[string]bool{}
	}
	var wanted []projectOffer
	for _, o := range d.offers {
		if d.checked[o.key] {
			wanted = append(wanted, o)
			delete(d.prefs.Skip, o.key)
			if d.prefs.Imported == nil {
				d.prefs.Imported = map[string]bool{}
			}
			d.prefs.Imported[o.key] = true
			for _, ch := range o.children {
				wanted = append(wanted, ch)
				delete(d.prefs.Skip, ch.key)
				d.prefs.Imported[ch.key] = true
			}
		} else {
			d.prefs.Skip[o.key] = true
		}
	}
	if e := persistProjectPrefs(d.prefs); e != nil {
		a.showError(e.Error())
		return
	}
	if len(wanted) == 0 {
		d.open = false
		return
	}
	d.saving = true
	go func() {
		var failed []string
		var added []api.Workspace
		for _, o := range wanted {
			_, e := c.CreateWorkspace(a.ctx, o.path, o.title)
			if e != nil {
				var h *api.Error
				if !errors.As(e, &h) || h.Status != 409 {
					failed = append(failed, o.title)
					continue
				}
			}
			added = append(added, api.Workspace{Path: o.path})
		}
		a.update(func() {
			if a.client != c {
				return
			}
			d.saving = false
			d.open = false
			d.offers = pruneProjectOffers(append(append([]api.Workspace(nil), a.sb.workspaces...), added...), d.offers)
			a.sbFetchWorkspacesThen(func() {})
			if len(failed) > 0 {
				a.showError("Could not import: " + strings.Join(failed, ", "))
			}
		})
	}()
}

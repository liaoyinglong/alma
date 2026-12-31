package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
	inv "github.com/yetone/alma/desktop-native/internal/projectinventory"
	"github.com/yetone/alma/desktop-native/internal/sidecar"
	"github.com/yetone/alma/desktop-native/internal/theme"
	"os"
	"path/filepath"
	"sort"
	"strings"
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
	checked              map[string]bool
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
			if o.child && o.title == filepath.Base(f.Path) {
				o.title = b.Branch
			}
			if o.child && o.title != b.Branch {
				o.title += " · " + b.Branch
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
func (a *App) openProjectPicker() {
	p := &a.sb.discovery.picker
	p.checked = map[string]bool{}
	for _, o := range p.offers {
		p.checked[o.key] = !p.prefs.Skip[o.key] && !p.prefs.Imported[o.key]
	}
	p.open = true
}
func (a *App) importProjectsRow(c *ui.Context, p *theme.Palette) {
	d := &a.sb.discovery.picker
	label := "Import from Herdr"
	if n := len(d.offers); n > 0 {
		label += fmt.Sprintf(" (%d)", n)
	}
	b := ui.ButtonBase(c.Key("project-import")).Height(mgRowH).AlignItems(ui.Center).Justify(ui.Start).Radius(mgRowRadius).PaddingX(8).Gap(8).Label(label)
	if b.Hovered() {
		b.Background(sbHoverFill(p))
	}
	b.Children(func() {
		ui.Icon(c, sbIFolderPlus).Size(13, 13).TextColor(p.MutedForeground)
		ui.Text(c, label).FontSize(12).TextColor(p.MutedForeground)
	})
	if b.Clicked() {
		a.openProjectPicker()
	}
}
func (a *App) importProjectsDialog(c *ui.Context, p *theme.Palette) {
	d := &a.sb.discovery.picker
	close := func() { d.open = false }
	pjDialog(c, p, "project-import-dialog", &d.pres, d.open, close, pjDlgOpts{w: 520, top: -1, fixedH: 400}, func() {
		pjHeader(c, p, "Import projects from Herdr", "Select the Herdr workspaces and Git checkouts to add. Only project names and folders are imported.")
		ui.Row(c).Padding(2, 18, 6, 18).Gap(6).Children(func() {
			if mgBtn(c, p, btnOpt{Sm: true, Label: "Select all"}).Clicked() {
				for _, o := range d.offers {
					d.checked[o.key] = true
				}
			}
			if mgBtn(c, p, btnOpt{Sm: true, Label: "Select none"}).Clicked() {
				for _, o := range d.offers {
					d.checked[o.key] = false
				}
			}
			ui.Spacer(c)
			if mgBtn(c, p, btnOpt{Sm: true, Label: "Refresh"}).Clicked() {
				a.discoverProjects(true)
			}
		})
		ui.Scroll(c.Key("import-options")).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).Padding(4, 18, 10, 18).Gap(8).Children(func() {
				if len(d.offers) == 0 {
					pjCaption(c, p, "No new local projects found. You can still add a folder manually.")
				}
				for _, o := range d.offers {
					ui.Column(c.Key(o.key)).Gap(2).Children(func() {
						if sCheckbox(c, p, o.title, d.checked[o.key], d.saving) && !d.saving {
							d.checked[o.key] = !d.checked[o.key]
						}
						pjCaption(c, p, o.path)
						for _, ch := range o.children {
							ui.Column(c.Key(ch.key)).PaddingStart(20).Gap(1).Children(func() {
								ui.Text(c, ch.title).FontSize(12).TextColor(p.MutedForeground)
								pjCaption(c, p, ch.path)
							})
						}
					})
				}
				if len(d.prefs.Archived) > 0 {
					ui.Text(c, "Archived in this sidebar").FontSize(13).FontWeight(600).TextColor(p.Foreground)
					for _, w := range a.sb.workspaces {
						if !d.prefs.Archived[w.ID] {
							continue
						}
						ui.Row(c.Key("restore:" + w.ID)).AlignItems(ui.Center).Gap(10).Children(func() {
							ui.Text(c, w.Name).Grow(1).TextColor(p.Foreground)
							if mgBtn(c, p, btnOpt{Sm: true, Label: "Restore " + w.Name}).Clicked() {
								a.archiveProject(w.ID, false)
							}
						})
					}
				}
			})
		})
		ui.Row(c).Padding(12, 18).Gap(8).Justify(ui.End).Children(func() {
			if mgBtn(c, p, btnOpt{Sm: true, Label: "Cancel"}).Clicked() {
				close()
			}
			if pjPrimarySmIcon(c, p, nil, "Save selection", d.saving).Clicked() && !d.saving {
				a.applyProjectSelection()
			}
		})
	})
}
func (a *App) applyProjectSelection() {
	d := &a.sb.discovery.picker
	c := a.client
	if !localProjectAPI(c) || a.rcRemote() || d.saving {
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
		for _, o := range wanted {
			_, e := c.CreateWorkspace(a.ctx, o.path, o.title)
			if e != nil {
				var h *api.Error
				if !errors.As(e, &h) || h.Status != 409 {
					failed = append(failed, o.title)
				}
			}
		}
		a.update(func() {
			d.saving = false
			d.open = false
			if a.client != c {
				return
			}
			a.sbFetchWorkspacesThen(func() {})
			if len(failed) > 0 {
				a.showError("Could not import: " + strings.Join(failed, ", "))
			}
		})
	}()
}

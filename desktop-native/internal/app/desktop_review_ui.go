package app

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

type reviewUIState struct {
	locate    *reviewItem
	store     *reviewStore // optional test override
	clipboard func(string) error
	edit      *reviewItem
	expanded  reviewScope
	observed  reviewItem
}

func reviewEnabled() bool { return !webBuild && desktopLiteEnabled() }

func (a *App) reviewStore() *reviewStore {
	if a.review.store != nil {
		return a.review.store
	}
	p := artPrefsPath()
	if p != "" {
		p = filepath.Join(filepath.Dir(p), "review-drafts.json")
	}
	return reviewStoreFor(p)
}

// Prefer the bound Files/Diff workspace. A closed dock can restore the
// same thread's queue from its own workspace metadata. Never fall back to
// another thread's visible workspace, or create a session just for Review.
func (a *App) reviewScopeFor(thread string) reviewScope {
	if !reviewEnabled() || a.rc.dock || thread == "" || a.client == nil {
		return reviewScope{}
	}
	t := a.threadByID(thread)
	if t == nil || t.IsIncognito {
		return reviewScope{}
	}
	s := a.artS()
	id := t.WorkspaceID
	if t.EnableArtifacts && t.ArtifactWorkspaceID != nil {
		id = t.ArtifactWorkspaceID
	}
	r := reviewScope{Endpoint: a.client.Base, Host: a.rc.host, Thread: thread}
	if s.threadID == thread && s.wsID != "" && s.wsPath != "" && !s.hd && (id == nil || *id == "" || *id == s.wsID) {
		r.Workspace, r.Root = s.wsID, s.wsPath
		r.Host += "|" + s.wsRemoteHostID
		if cl := s.cl(a); cl != nil {
			r.Endpoint = cl.Base
		}
		return r
	}
	if id == nil || *id == "" {
		return reviewScope{}
	}
	r.Workspace = *id
	if w := a.sbWorkspace(*id); w != nil {
		r.Root = w.Path
		r.Host += "|"
		if w.RemoteHostID != nil {
			r.Host += *w.RemoteHostID
		}
	} else if w := a.cmpWsFind(*id); w != nil {
		r.Root = w.Path
		r.Host += "|"
		if w.RemoteHostID != nil {
			r.Host += *w.RemoteHostID
		}
	}
	if !r.valid() {
		return reviewScope{}
	}
	return r
}

func (a *App) reviewScopeFile(s *artState) reviewScope {
	// A cross-computer external preview is not owned by the current Chat.
	if s == nil || s.files.extClient != nil || s.threadID == "" || s.threadID != a.current {
		return reviewScope{}
	}
	r := a.reviewScopeFor(s.threadID)
	if r.Workspace != s.wsID || r.Root != s.wsPath {
		return reviewScope{}
	}
	return r
}

func reviewPath(r reviewScope, path string) string {
	if rel, ok := c1ArtRelPath(path, r.Root); ok && rel != "" {
		return rel
	}
	return path
}

func (a *App) reviewItems(scope reviewScope) []reviewItem {
	if !scope.valid() {
		return nil
	}
	items, _ := a.reviewStore().list(scope)
	return items
}

func (a *App) reviewObserve(scope reviewScope, anchor reviewAnchor) {
	if !scope.valid() || anchor.Path == "" || anchor.Snapshot == "" {
		return
	}
	last := a.review.observed
	if last.Scope == scope && last.Anchor.Path == anchor.Path &&
		last.Anchor.Source == anchor.Source && last.Anchor.Snapshot == anchor.Snapshot {
		return
	}
	if err := a.reviewStore().observe(scope, anchor); err != nil {
		a.showError("Review: " + err.Error())
	}
	a.review.observed = reviewItem{Scope: scope, Anchor: anchor}
}

func reviewLineItem(items []reviewItem, anchor reviewAnchor, n int) *reviewItem {
	for i := range items {
		r := &items[i]
		if r.Anchor.Path == anchor.Path && r.Anchor.Side == anchor.Side &&
			r.Anchor.Source == anchor.Source && r.Anchor.Snapshot == anchor.Snapshot &&
			n >= r.Anchor.Start && n <= r.Anchor.End {
			return r
		}
	}
	return nil
}

func (a *App) reviewOpen(scope reviewScope, anchor reviewAnchor) {
	if !scope.valid() || !anchor.valid() {
		return
	}
	a.review.edit = &reviewItem{Scope: scope, Anchor: anchor}
}

func (a *App) reviewEdit(item reviewItem) { a.review.edit = &item }

func (a *App) reviewDelete(item reviewItem) {
	if removed, err := a.reviewStore().remove([]reviewItem{item}); err != nil {
		a.showError("Review: " + err.Error())
	} else if len(removed) == 0 {
		a.showToast("Review changed or was already removed")
	} else if a.review.edit != nil && a.review.edit.ID == item.ID {
		a.review.edit = nil
	}
}

// One small anchored affordance for both viewers, independent of text
// selection (a gutter click must not submit a Chat or change file contents).
func (a *App) reviewMarker(c *ui.Context, p *theme.Palette, scope reviewScope, anchor reviewAnchor, items []reviewItem, line int, open func()) {
	if !scope.valid() || line <= 0 || anchor.Path == "" || anchor.Snapshot == "" {
		return
	}
	item := reviewLineItem(items, anchor, line)
	label := fmt.Sprintf("Add review on %s line %d", anchor.Side, line)
	glyph := "+"
	if item != nil {
		label = fmt.Sprintf("Edit review on %s line %d", anchor.Side, line)
		glyph = "●"
	}
	b := ui.ButtonBase(c).Label(label).Tooltip(label).Unselectable().Width(18).FillHeight().Shrink(0).AlignItems(ui.Center).Justify(ui.Center).Radius(3)
	fg := p.MutedForeground.Alpha(.55)
	if item != nil || b.Hovered() {
		fg = p.Primary
		b.Background(p.Primary.Alpha(.10))
	}
	b.Children(func() { ui.Text(c, glyph).FontSize(textXs).TextColor(fg).Unselectable() })
	if b.Clicked() {
		if item != nil {
			a.reviewEdit(*item)
		} else {
			open()
		}
	}
}

func (a *App) reviewOverlay(c *ui.Context, p *theme.Palette) {
	item := a.review.edit
	if item == nil {
		return
	}
	ww, wh := c.Size()
	w, h := min(float32(480), max(float32(1), ww-24)), min(float32(348), max(float32(1), wh-24))
	ui.Overlay(c, func() {
		root := ui.Box(c.Key("desktop-review-modal")).Absolute().Left(0).Top(0).Right(0).Bottom(0).Modal()
		if root.OverlayShortcut(0, ui.KeyEscape) {
			a.review.edit = nil
			return
		}
		root.Children(func() {
			ui.Box(c).Fill().Background(lightScrim(ui.RGBA(0, 0, 0, .26)))
			popShadow(ui.Column(c.Key("desktop-review-card")).Absolute().Top((wh-h)/2).Left((ww-w)/2).
				Width(w).Height(h).Radius(radiusMd+3).Padding(12).Gap(8).Background(p.Popover).Border(1, p.Border), p).
				Children(func() {
					title := "Add review"
					if item.ID != "" {
						title = "Edit review"
					}
					ui.Text(c, title).FontSize(textSm).FontWeight(600).TextColor(p.Foreground)
					ui.Text(c, reviewWhere(item.Anchor)).Font(theme.FontMono).FontSize(textXs).MaxLines(2).Ellipsis("…").TextColor(p.MutedForeground)
					if item.Stale {
						ui.Text(c, "Older snapshot · original location preserved").FontSize(textXs).TextColor(p.MutedForeground)
					}
					if item.Anchor.Excerpt != "" {
						ui.Text(c, item.Anchor.Excerpt).Font(theme.FontMono).FontSize(textXs).TextColor(p.MutedForeground).
							Background(p.Muted.Alpha(.4)).Padding(6).Radius(4).MaxLines(3).Ellipsis("…").Wrap().FillWidth()
					}
					field := ui.TextAreaBase(c.Key("review-comment"), &item.Comment).Label("Review comment").Placeholder("What should change?").
						FillWidth().Grow(1).MinHeight(36).Border(1, p.Border).Radius(radiusMd).Padding(7).Background(p.Background).
						TextColor(p.Foreground).FontSize(textSm).AutoFocus()
					_ = field
					ui.Row(c).FillWidth().AlignItems(ui.Center).Gap(6).Children(func() {
						if item.ID != "" && artGBtn(c.Key("delete"), p, artGGhost, 28, 9, false, nil, false, "Delete review", false).Clicked() {
							a.reviewDelete(*item)
						}
						ui.Box(c).Grow(1)
						if artGBtn(c.Key("cancel"), p, artGGhost, 28, 9, false, nil, false, i18n.T("common.cancel", "Cancel"), false).Clicked() {
							a.review.edit = nil
						}
						if artGBtn(c.Key("save"), p, artGOutline, 28, 9, false, nil, false, "Save review", strings.TrimSpace(item.Comment) == "").Clicked() {
							if err := a.reviewStore().save(*item); err != nil {
								a.showError("Review: " + err.Error())
							} else {
								a.review.edit = nil
								a.showToast("Review saved")
							}
						}
					})
				})
		})
	})
}

func reviewClipboard(data string) error {
	if !mygo.App.IsReady() {
		return errors.New("clipboard unavailable")
	}
	return mygo.Clipboard.Write(transfer.TextData(data))
}

func (a *App) reviewCopy(scope reviewScope) {
	clipboard := a.review.clipboard
	if clipboard == nil {
		clipboard = reviewClipboard
	}
	store := a.reviewStore()
	n, removed, err := store.copyAll(scope, clipboard)
	if err != nil {
		if n > 0 {
			a.showError("Reviews copied, but could not clear saved reviews: " + err.Error())
		} else {
			a.showError("Could not copy reviews: " + err.Error())
		}
		return
	}
	if n == 0 {
		return
	}
	title := fmt.Sprintf("Copied %d reviews", n)
	if n != len(removed) {
		title += " · newer reviews kept"
	}
	t := a.pushToast(toastSuccess, title, "Paste into any Agent")
	if len(removed) > 0 {
		t.action = "Undo clear"
		t.onAction = func() {
			if err := store.restore(removed); err != nil {
				a.showError("Review: " + err.Error())
			} else {
				a.showToast("Reviews restored")
			}
		}
	}
}

// A compact, collapsible queue next to Chat, not another permanent panel.
// A single Copy button is available even when the list is collapsed.
func (a *App) reviewQueue(c *ui.Context, p *theme.Palette, scope reviewScope) {
	if !scope.valid() {
		return
	}
	items := a.reviewItems(scope)
	if len(items) == 0 {
		return
	}
	open := a.review.expanded == scope
	ui.Column(c.Key("review-queue")).FillWidth().Padding(4, 8, 4, 8).Gap(4).
		Radius(radiusMd).Border(1, p.Border).Background(p.Muted.Alpha(.2)).Children(func() {
		ui.Row(c).FillWidth().Gap(5).AlignItems(ui.Center).Children(func() {
			label := fmt.Sprintf("Review %d", len(items))
			if open {
				label += " ▴"
			} else {
				label += " ▾"
			}
			if artGBtn(c.Key("expand"), p, artGGhost, 26, 6, false, nil, false, label, false).Clicked() {
				if open {
					a.review.expanded = reviewScope{}
				} else {
					a.review.expanded = scope
				}
			}
			ui.Box(c).Grow(1)
			if artGBtn(c.Key("copy"), p, artGOutline, 26, 8, false, nil, false, "Copy all", false).Clicked() {
				a.reviewCopy(scope)
			}
		})
		if !open {
			return
		}
		ui.Scroll(c.Key("review-list")).FillWidth().MaxHeight(170).Children(func() {
			ui.Column(c).FillWidth().Gap(4).Children(func() {
				for _, item := range items {
					ui.Row(c.Key(item.ID)).FillWidth().Gap(4).Padding(3).AlignItems(ui.Center).Children(func() {
						b := ui.ButtonBase(c.Key("view")).Label("View review " + reviewWhere(item.Anchor)).Grow(1).MinWidth(0).AlignItems(ui.Start).Justify(ui.Start)
						b.Children(func() {
							ui.Column(c).FillWidth().MinWidth(0).Gap(2).Children(func() {
								label := reviewWhere(item.Anchor)
								if item.Stale {
									label += " · older snapshot"
								}
								ui.Text(c, label).Font(theme.FontMono).FontSize(textXs).MaxLines(1).Ellipsis("…").TextColor(p.MutedForeground)
								ui.Text(c, item.Comment).FontSize(textXs).MaxLines(2).Ellipsis("…").Wrap().TextColor(p.Foreground)
							})
						})
						if b.Clicked() {
							a.reviewEdit(item)
						}
						if item.Anchor.Side == "File" && !item.Stale && artGBtn(c.Key("locate"), p, artGGhost, 24, 4, false, nil, false, "Open", false).Clicked() {
							a.review.locate = &item
							a.artOpenFile(item.Anchor.Path)
						}
						if artGBtn(c.Key("remove"), p, artGGhost, 24, 4, false, nil, false, "×", false).Clicked() {
							a.reviewDelete(item)
						}
					})
				}
			})
		})
	})
}

func reviewFileAnchor(path, snapshot, text string, start, end int) reviewAnchor {
	lines := strings.Split(text, "\n")
	if start <= 0 || end < start || end > len(lines) {
		return reviewAnchor{}
	}
	excerpt, clipped := reviewClip(strings.Join(lines[start-1:end], "\n"))
	return reviewAnchor{Path: path, Side: "File", Source: "file", Snapshot: snapshot, Start: start, End: end, Excerpt: excerpt, ExcerptClipped: clipped}
}

// preview has a cached immutable content object, so never hash large files at
// scrolling/rendering frequency. All selections are made against raw text.
func (a *App) reviewFileFrame(s *artState) (reviewScope, reviewAnchor, []reviewItem) {
	scope := a.reviewScopeFile(s)
	v := &s.files.view
	if !scope.valid() || v.content == nil || v.loading {
		return reviewScope{}, reviewAnchor{}, nil
	}
	if v.reviewHashOf != v.content {
		v.reviewHashOf, v.reviewHash = v.content, reviewDigest(v.content.Content)
	}
	anchor := reviewAnchor{Path: reviewPath(scope, v.path), Side: "File", Source: "file", Snapshot: v.reviewHash}
	a.reviewObserve(scope, anchor)
	if loc := a.review.locate; loc != nil && loc.Scope == scope && loc.Anchor.Path == anchor.Path {
		a.review.locate = nil
		if loc.Anchor.Snapshot == anchor.Snapshot {
			s.files.gotoPath, s.files.gotoLine = v.path, loc.Anchor.Start
		} else {
			a.showToast("File changed; original review location kept")
		}
	}
	return scope, anchor, a.reviewItems(scope)
}

func (a *App) reviewFileSelection(s *artState, start, end int) bool {
	scope, anchor, _ := a.reviewFileFrame(s)
	if !scope.valid() || start <= 0 {
		return false
	}
	anchor = reviewFileAnchor(anchor.Path, anchor.Snapshot, s.files.view.content.Content, start, end)
	if !anchor.valid() {
		return false
	}
	a.reviewOpen(scope, anchor)
	return true
}

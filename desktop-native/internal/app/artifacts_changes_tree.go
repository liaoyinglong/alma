package app

// Desktop Changes is a recorded agent operation log. Review checkmarks refer
// to the exact recorded versions, never Git staging or inline Review drafts.
import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

func changeDigest(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// Do not use this computer's filepath rules on remote Windows paths. Only
// Windows absolute paths have backslash separators; POSIX backslashes can be
// real filename characters. Preserve case (including case-sensitive Windows
// directories), except the drive letter. Do not collapse ".." through symlinks.
func changePath(p string) (string, bool) {
	win := (len(p) > 2 && p[1] == ':' && (p[2] == '/' || p[2] == '\\')) || strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, "//")
	if win {
		p = strings.ReplaceAll(p, `\`, "/")
		if len(p) > 1 && p[1] == ':' {
			p = strings.ToUpper(p[:1]) + p[1:]
		}
	}
	return p, win
}

func changeFileKey(p string) string {
	p, _ = changePath(p)
	return "file:" + p
}

type changeTreeNode struct {
	id, name, tip, revision string
	file                    *artDiffFile
	children                []*changeTreeNode
	count                   int
	files                   []*changeTreeNode
	writes, edits           int
}

type changeTreeRow struct {
	n     *changeTreeNode
	depth int
}

type changeTreeState struct {
	root      *changeTreeNode
	boundRoot string
	closed    map[string]bool
	hide      bool
	scope     reviewScope
	marks     map[string]string
	store     *changeMarkStore
	built     int
}

func changePathParts(root, raw string) (string, []string) {
	p, win := changePath(raw)
	r, rwin := changePath(root)
	r = strings.TrimRight(r, "/")
	if rwin && !win && !strings.HasPrefix(p, "/") {
		p = strings.ReplaceAll(p, `\`, "/")
	}
	if p == "" {
		return "Relative paths", []string{raw}
	}
	parts := strings.Split(strings.TrimLeft(p, "/"), "/")
	abs := strings.HasPrefix(p, "/") || win
	for _, part := range parts {
		if part == ".." || part == "." || part == "" {
			// The log has no per-tool working directory or canonical file id.
			// Keep ambiguous paths visible, with their complete identity.
			return "Relative paths", []string{raw}
		}
	}
	if abs && root != "" && win == rwin && (r == "" && strings.HasPrefix(p, "/") || strings.HasPrefix(p, r+"/")) {
		return "", strings.Split(strings.TrimPrefix(p, r+"/"), "/")
	}
	if abs {
		if !win {
			parts = append([]string{"/"}, parts...)
		}
		if strings.HasPrefix(p, "//") && len(parts) > 0 {
			parts[0] = "//" + parts[0]
		}
		return "Outside workspace", parts
	}
	// Raw relative inputs can come from subagents with other CWDs. In
	// particular a bare basename is not proof of a workspace-root file.
	// Keep relative paths separate from absolute paths, never guess aliases.
	if strings.Contains(p, "\\") {
		return "Relative paths", []string{raw}
	}
	return "Relative paths", parts
}

func changeTreeBuild(st *artDiffState, root string) *changeTreeNode {
	top := &changeTreeNode{id: "root"}
	dirs := map[string]*changeTreeNode{"root": top}
	for i := range st.files {
		f := &st.files[i]
		group, parts := changePathParts(root, f.path)
		parent := top
		dirNames := append([]string(nil), parts[:len(parts)-1]...)
		if group != "" {
			key := "group:" + group
			n := dirs[key]
			if n == nil {
				n = &changeTreeNode{id: key, name: group, tip: group}
				dirs[key] = n
				top.children = append(top.children, n)
			}
			parent = n
		}
		for _, name := range dirNames {
			key := parent.id + "/" + fmt.Sprintf("%d:", len(name)) + name
			n := dirs[key]
			if n == nil {
				tip := name
				if parent.tip != "" {
					tip = parent.tip + "/" + name
				}
				n = &changeTreeNode{id: key, name: name, tip: tip}
				parent.children = append(parent.children, n)
				dirs[key] = n
			}
			parent = n
		}
		n := &changeTreeNode{id: changeFileKey(f.path), name: parts[len(parts)-1], tip: f.path, file: f, count: 1}
		h := sha256.New()
		for _, ch := range f.changes {
			// Fixed-size per-record digest retains order and all content, not
			// just the final tool call or a +/- count.
			h.Write([]byte(ch.revision))
			if ch.Type == "edit" {
				n.edits++
			} else {
				n.writes++
			}
		}
		n.revision = hex.EncodeToString(h.Sum(nil))
		n.files = []*changeTreeNode{n}
		parent.children = append(parent.children, n)
	}
	var finalize func(*changeTreeNode)
	finalize = func(n *changeTreeNode) {
		if n.file != nil {
			return
		}
		sort.SliceStable(n.children, func(i, j int) bool {
			a, b := n.children[i], n.children[j]
			ag, bg := strings.HasPrefix(a.id, "group:"), strings.HasPrefix(b.id, "group:")
			if ag != bg {
				return !ag
			}
			if (a.file == nil) != (b.file == nil) {
				return a.file == nil
			}
			return strings.ToLower(a.name) < strings.ToLower(b.name)
		})
		for _, c := range n.children {
			finalize(c)
			n.count += c.count
			n.files = append(n.files, c.files...)
		}
	}
	finalize(top)
	return top
}

func (t *changeTreeState) checked(n *changeTreeNode) int {
	num := 0
	for _, f := range n.files {
		if t.marks[f.id] == f.revision {
			num++
		}
	}
	return num
}

func (t *changeTreeState) rows() []changeTreeRow {
	var rows []changeTreeRow
	var visit func(*changeTreeNode, int)
	visit = func(n *changeTreeNode, depth int) {
		if t.scope.valid() && t.hide && t.checked(n) == n.count {
			return
		}
		// Familiar compact folders: a single-child directory chain adds
		// no useful choice until a branch or file. Preserve the outer
		// directory's collapse id and the complete path tooltip.
		row := n
		if n.file == nil && n.id != "group:Relative paths" && n.id != "group:Outside workspace" {
			last := n
			name := n.name
			for len(last.children) == 1 && last.children[0].file == nil {
				last = last.children[0]
				name += "/" + last.name
			}
			if last != n {
				compact := *last
				compact.id = n.id
				compact.name = name
				row = &compact
			}
		}
		rows = append(rows, changeTreeRow{row, depth})
		if row.file != nil || t.closed[row.id] {
			return
		}
		for _, child := range row.children {
			visit(child, depth+1)
		}
	}
	for _, child := range t.root.children {
		visit(child, 0)
	}
	return rows
}

// Scope uses the dock's bound workspace and actual owner, not its basename,
// current Git branch or whichever other main chat is selected. Incognito and
// incomplete bindings never acquire persisted Review checkmarks.
func (a *App) changeTreeScope(s *artState) reviewScope {
	if a.client == nil || s.threadID == "" || s.wsID == "" || s.wsPath == "" || s.binding {
		return reviewScope{}
	}
	if !s.hd && !artIsHd(s.threadID) {
		t := a.threadByID(s.threadID)
		if t == nil || t.IsIncognito {
			return reviewScope{}
		}
		id := t.WorkspaceID
		if t.EnableArtifacts && t.ArtifactWorkspaceID != nil {
			id = t.ArtifactWorkspaceID
		}
		if id != nil && *id != "" && *id != s.wsID {
			return reviewScope{}
		}
	}
	cl := s.cl(a)
	if cl == nil || cl.Base == "" {
		return reviewScope{}
	}
	host := a.rc.host + "|" + s.wsRemoteHostID
	if s.hd || artIsHd(s.threadID) {
		host += "|" + artHdHost(s.threadID) + "|" + s.hdSide.host
	}
	return reviewScope{Endpoint: cl.Base, Host: host, Thread: s.threadID, Workspace: s.wsID, Root: s.wsPath}
}

type changeMarkStore struct {
	mu     sync.Mutex
	path   string
	loaded bool
	err    error
	marks  map[string]map[string]string
}

var changeMarkStores = struct {
	sync.Mutex
	byPath map[string]*changeMarkStore
}{byPath: map[string]*changeMarkStore{}}

func changeMarkStoreFor(path string) *changeMarkStore {
	changeMarkStores.Lock()
	defer changeMarkStores.Unlock()
	s := changeMarkStores.byPath[path]
	if s == nil {
		s = &changeMarkStore{path: path}
		changeMarkStores.byPath[path] = s
	}
	return s
}

func changeScopeKey(s reviewScope) string {
	b, _ := json.Marshal(s)
	return changeDigest(b)
}
func (s *changeMarkStore) load() error {
	if s.loaded {
		return s.err
	}
	s.loaded = true
	s.marks = map[string]map[string]string{}
	if s.path == "" {
		s.err = fmt.Errorf("reviewed status storage unavailable")
		return s.err
	}
	b, e := os.ReadFile(s.path)
	if os.IsNotExist(e) {
		return nil
	}
	if e == nil {
		e = json.Unmarshal(b, &s.marks)
	}
	if s.marks == nil {
		s.marks = map[string]map[string]string{}
	}
	s.err = e
	return e
}
func (s *changeMarkStore) view(scope reviewScope, root *changeTreeNode) (map[string]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if e := s.load(); e != nil {
		return nil, e
	}
	key := changeScopeKey(scope)
	cur := s.marks[key]
	next := make(map[string]string, len(cur))
	for k, v := range cur {
		next[k] = v
	}
	stale := false
	for _, f := range root.files {
		if v := next[f.id]; v != "" && v != f.revision {
			delete(next, f.id)
			stale = true
		}
	}
	if stale {
		if e := s.replace(key, next); e != nil {
			return next, e
		}
	}
	return next, nil
}
func (s *changeMarkStore) replace(key string, next map[string]string) error {
	all := make(map[string]map[string]string, len(s.marks))
	for k, v := range s.marks {
		all[k] = v
	}
	if len(next) == 0 {
		delete(all, key)
	} else {
		all[key] = next
	}
	b, e := json.Marshal(all)
	if e == nil {
		e = reviewAtomicWrite(s.path, b)
	}
	if e == nil {
		s.marks = all
	}
	return e
}
func (s *changeMarkStore) toggle(scope reviewScope, n *changeTreeNode, on bool) (map[string]string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !scope.valid() {
		return nil, fmt.Errorf("reviewed status needs a bound workspace")
	}
	if e := s.load(); e != nil {
		return nil, e
	}
	key := changeScopeKey(scope)
	next := map[string]string{}
	for k, v := range s.marks[key] {
		next[k] = v
	}
	for _, f := range n.files {
		if on {
			next[f.id] = f.revision
		} else {
			delete(next, f.id)
		}
	}
	if e := s.replace(key, next); e != nil {
		return nil, e
	}
	return next, nil
}

func (a *App) artChangesTree(c *ui.Context, p *theme.Palette, s *artState) {
	st := &s.diff
	t := &st.tree
	scope := a.changeTreeScope(s)
	rebuild := t.root == nil || t.boundRoot != s.wsPath
	if rebuild {
		t.root = changeTreeBuild(st, s.wsPath)
		t.boundRoot = s.wsPath
	}
	if t.closed == nil {
		t.closed = map[string]bool{}
	}
	if t.store == nil {
		prefs := artPrefsPath()
		if prefs != "" {
			prefs = filepath.Join(filepath.Dir(prefs), "changes-reviewed.json")
		}
		t.store = changeMarkStoreFor(prefs)
	}
	if rebuild || scope != t.scope {
		t.scope = scope
		t.marks = nil
		if scope.valid() {
			marks, _ := t.store.view(scope, t.root)
			t.marks = marks
		}
	}
	done := t.checked(t.root)
	total := t.root.count
	ui.Row(c.Key("review-controls")).FillWidth().Height(31).Padding(0, 9).Gap(7).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(p.Border.Alpha(.5)).Shrink(0).Children(func() {
		if scope.valid() {
			if artGCheckbox3(c.Key("review-all"), p, done == total, done > 0 && done < total, false, i18n.T("artifactsUi.reviewAllFiles", "Review all files")) {
				a.changeTreeToggle(t, t.root, done != total)
			}
			ui.Text(c, i18n.T("artifactsUi.reviewedCount", "{{done}}/{{total}} reviewed", "done", done, "total", total)).FontSize(textXs).FontWeight(500).TextColor(p.Foreground.Alpha(.8)).Shrink(1).MinWidth(0).MaxLines(1)
			ui.Spacer(c)
			label := i18n.T("artifactsUi.hideReviewed", "Hide reviewed")
			if t.hide {
				label = i18n.T("artifactsUi.showReviewed", "Show reviewed")
			}
			b := ui.ButtonBase(c.Key("hide-reviewed")).Height(24).Radius(radiusSm).Padding(0, 5).AlignItems(ui.Center).Label(label).Tooltip(label).Shrink(0)
			if b.Hovered() || t.hide {
				b.Background(p.Muted)
			}
			b.Children(func() { ui.Text(c, label).FontSize(textXs).TextColor(p.Foreground.Alpha(.8)) })
			if b.Clicked() {
				t.hide = !t.hide
				st.sc.Y = 0
			}
		} else {
			ui.Text(c, i18n.T("artifactsUi.filesByFolder", "Files by folder")).FontSize(textXs).TextColor(p.MutedForeground)
		}
	})
	rows := t.rows()
	if len(rows) == 0 {
		artDiffCentered(c, p, artGICheck, p.MutedForeground, i18n.T("artifactsUi.allFilesReviewed", "All files reviewed"), true, i18n.T("artifactsUi.showReviewedHint", "Show reviewed to reopen a comparison."), nil)
		return
	}
	const rowH float32 = 28
	sc := ui.Scroll(c.Key("changes-tree-scroll")).TrackScroll(&st.sc).Grow(1).Shrink(1).MinHeight(0).FillWidth()
	vp := sc.Bounds()
	h := vp.H
	if h <= 0 {
		h = 800
	}
	y := min(st.sc.Y, max(float32(0), float32(len(rows))*rowH-h))
	lo := max(0, int(y/rowH)-8)
	hi := min(len(rows), int((y+h)/rowH)+9)
	t.built = hi - lo
	wide := vp.W == 0 || vp.W >= 350
	sc.Children(func() {
		ui.Box(c.Key("changes-tree-body")).FillWidth().Height(float32(len(rows)) * rowH).Shrink(0).Children(func() {
			for i := lo; i < hi; i++ {
				r := rows[i]
				cc := c.Key(r.n.id)
				ui.Row(cc).Absolute().Top(float32(i)*rowH).Left(0).Right(0).Height(rowH).AlignItems(ui.Center).Padding(0, 8, 0, 8+min(float32(r.depth)*10, 30)).Gap(6).Children(func() {
					a.changeTreeRow(cc, p, s, t, r.n, wide)
				})
			}
		})
	})
}

func (a *App) changeTreeToggle(t *changeTreeState, n *changeTreeNode, on bool) {
	marks, e := t.store.toggle(t.scope, n, on)
	if e != nil {
		a.showError(i18n.T("artifactsUi.reviewSaveFailed", "Could not save reviewed status: {{error}}", "error", e.Error()))
		return
	}
	t.marks = marks
}

func (a *App) changeTreeRow(c *ui.Context, p *theme.Palette, s *artState, t *changeTreeState, n *changeTreeNode, wide bool) {
	num := t.checked(n)
	checked := num == n.count
	if t.scope.valid() {
		label := i18n.T("artifactsUi.reviewFile", "Review {{path}}", "path", n.tip)
		if n.file == nil {
			label = i18n.T("artifactsUi.reviewFolder", "Review folder {{path}}", "path", n.tip)
		}
		if artGCheckbox3(c.Key("review"), p, checked, num > 0 && !checked, false, label) {
			a.changeTreeToggle(t, n, !checked)
		}
	}
	fg := p.Foreground
	if checked {
		fg = p.MutedForeground
	}
	label := n.tip
	if n.file == nil {
		label = i18n.T("artifactsUi.toggleReviewFolder", "Toggle folder {{path}}", "path", n.tip)
	}
	b := ui.ButtonBase(c.Key("row")).Grow(1).Shrink(1).MinWidth(0).FillHeight().Gap(5).Radius(radiusSm).AlignItems(ui.Center).Justify(ui.Start).Label(label).Tooltip(label)
	if b.Hovered() {
		b.Background(rowHover(p))
	}
	if n.file == nil {
		b.Children(func() {
			open := !t.closed[n.id]
			foldTurn(c, ui.Icon(c, artGIChevronRight).Size(12, 12).Shrink(0).TextColor(p.MutedForeground), open, 0, 90)
			ic := artFIFolder
			if open {
				ic = artFIFolderOpen
			}
			ui.Icon(c, ic).Size(13, 13).TextColor(fg).Shrink(0)
			name := n.name
			if n.id == "group:Relative paths" {
				name = i18n.T("artifactsUi.relativeChangesPaths", "Relative paths")
			}
			if n.id == "group:Outside workspace" {
				name = i18n.T("artifactsUi.outsideChangesWorkspace", "Outside workspace")
			}
			ui.Text(c, name).FontSize(textSm).FontWeight(500).TextColor(fg).MaxLines(1).Ellipsis("…").Grow(1).MinWidth(0)
			stats := itoa(n.count)
			if t.scope.valid() {
				stats = fmt.Sprintf("%d/%d", num, n.count)
			}
			ui.Text(c, stats).FontSize(textXs).TextColor(p.MutedForeground).Shrink(0).Tooltip(i18n.T("artifactsUi.folderReviewedCount", "{{done}} of {{total}} files reviewed", "done", num, "total", n.count))
		})
		if b.Clicked() {
			t.closed[n.id] = !t.closed[n.id]
		}
		return
	}
	f := n.file
	b.ContextMenu(func(m *ui.Menu) {
		group, _ := changePathParts(s.wsPath, f.path)
		if group == "" {
			artPathMenu(c, m, s, f.path)
			return
		}
		// An unresolved relative log path has no proven absolute alias.
		// Copy what the tool recorded instead of inventing a current CWD.
		label := i18n.T("fileExplorer.contextMenu.copyRelativePath", "Copy Relative Path")
		if artIsAbs(f.path) {
			label = i18n.T("fileExplorer.contextMenu.copyAbsolutePath", "Copy Absolute Path")
		}
		if m.Item(label).Chosen() {
			c.WriteClipboard(f.path)
		}
	})
	b.Children(func() {
		ic := artGIFilePen
		color := tone2(p, artGSky600, artGSky400)
		if n.writes > 0 {
			ic = artGIFileCode
			color = tone2(p, artGEmerald600, artGEmerald400)
		}
		ui.Icon(c, ic).Size(13, 13).TextColor(color.Alpha(.8)).Shrink(0)
		ui.Text(c, n.name).FontSize(textSm).TextColor(fg).MaxLines(1).Ellipsis("…").Grow(1).MinWidth(0)
		kind := artDiffKinds(f)
		if !wide {
			var parts []string
			if n.writes > 0 {
				parts = append(parts, "W"+itoa(n.writes))
			}
			if n.edits > 0 {
				parts = append(parts, "E"+itoa(n.edits))
			}
			kind = strings.Join(parts, " ")
		}
		for _, ch := range f.changes {
			if ch.ReplaceAll {
				kind += " · all"
				break
			}
		}
		ui.Text(c, kind).FontSize(textXs).TextColor(p.MutedForeground).Shrink(0).Tooltip(artDiffKinds(f))
		add, del := 0, 0
		for _, ch := range f.changes {
			if d := s.diff.changeDiff(ch); d != nil {
				add += d.added
				del += d.removed
			} else {
				add += len(artDiffSplit(ch.Content))
			}
		}
		ui.Text(c, "-"+itoa(del)).FontSize(textXs).TextColor(tone2(p, artGRose600, artGRose400)).Shrink(0)
		ui.Text(c, "+"+itoa(add)).FontSize(textXs).TextColor(tone2(p, artGEmerald600, artGEmerald400)).Shrink(0)
	})
	if b.Clicked() {
		a.artDiffOpenFile(s, f)
	}
}

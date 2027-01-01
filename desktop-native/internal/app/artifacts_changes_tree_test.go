package app

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

const changesTreeRoot = "C:\\Users\\demo\\work\\alma"

func changesTreeRaw(chs []artDiffChange) []json.RawMessage {
	var raw []json.RawMessage
	for _, ch := range chs {
		b, _ := json.Marshal(ch)
		raw = append(raw, b)
	}
	return raw
}
func changesTreeFixture() []artDiffChange {
	paths := []string{
		changesTreeRoot + "\\desktop-native\\internal\\app\\settings_chromerelay.go",
		changesTreeRoot + "\\desktop-native\\internal\\app\\view.go",
		changesTreeRoot + "\\server-go\\internal\\relay\\settings_chromerelay.go",
		changesTreeRoot + "\\server-go\\internal\\relay\\hub.go",
		"ws.go", "hub.go", "src/worker/ws.go",
		changesTreeRoot + "-other\\server-go\\hub.go",
	}
	var chs []artDiffChange
	for i, p := range paths {
		chs = append(chs, artDiffChange{Type: "edit", FilePath: p, OldString: "return old", NewString: "return new", ToolCallID: fmt.Sprint(i)})
	}
	chs = append(chs, artDiffChange{Type: "write", FilePath: changesTreeRoot + "\\desktop-native\\internal\\app\\new.go", Content: "package app\n", BytesWritten: 12, ToolCallID: "new"})
	// The exact same Windows absolute identity, slash and drive spelling differ.
	chs = append(chs, artDiffChange{Type: "edit", FilePath: strings.ReplaceAll("c"+paths[0][1:], `\`, "/"), OldString: "return new", NewString: "return final", ToolCallID: "again"})
	return chs
}
func TestSideDiffChangesTreeIdentityAndRevisions(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	chs := changesTreeFixture()
	st := &artDiffState{}
	raw := changesTreeRaw(chs)
	st.parse(raw)
	root := changeTreeBuild(st, changesTreeRoot)
	rows := (&changeTreeState{root: root}).rows()
	var external, relative bool
	for _, r := range rows {
		if r.n.name == "C:/Users/demo/work/alma-other/server-go" {
			external = true
		}
		if r.n.name == "src/worker" {
			relative = true
		}
	}
	if !external || !relative {
		t.Fatal("single-child paths are not compacted")
	}
	if root.count != 9 || artDiffFileCount(raw) != 9 {
		t.Fatalf("count mismatch tree=%d badge=%d", root.count, artDiffFileCount(raw))
	}
	var named []*changeTreeNode
	for _, f := range root.files {
		if f.name == "settings_chromerelay.go" {
			named = append(named, f)
		}
	}
	if len(named) != 2 || named[0].id == named[1].id {
		t.Fatalf("basename collision: %v", named)
	}
	a, b := changePathParts(changesTreeRoot, chs[0].FilePath)
	if a != "" || strings.Join(b, "/") != "desktop-native/internal/app/settings_chromerelay.go" {
		t.Fatalf("workspace path %q %v", a, b)
	}
	for _, path := range []string{"ws.go", "src/worker/ws.go", "../outside.go"} {
		if g, _ := changePathParts(changesTreeRoot, path); g != "Relative paths" {
			t.Fatalf("relative path guessed: %s %s", path, g)
		}
	}
	if g, _ := changePathParts(changesTreeRoot, chs[7].FilePath); g != "Outside workspace" {
		t.Fatalf("prefix collision grouped as workspace: %s", g)
	}
	if changeFileKey("/home/a/F.go") == changeFileKey("/home/a/f.go") || changeFileKey("C:/a/F.go") == changeFileKey("C:/a/f.go") {
		t.Fatal("case-sensitive file identities collapsed")
	}
	if changeFileKey("hub.go") == changeFileKey(chs[3].FilePath) {
		t.Fatal("bare basename aliased")
	}
	scope := reviewScope{Endpoint: "http://example", Host: "host", Thread: "chat", Workspace: "ws", Root: changesTreeRoot}
	path := filepath.Join(t.TempDir(), "review.json")
	store := &changeMarkStore{path: path}
	marks, e := store.toggle(scope, root, true)
	if e != nil || len(marks) != 9 {
		t.Fatalf("toggle all %d %v", len(marks), e)
	}
	reopened := &changeMarkStore{path: path}
	marks, e = reopened.view(scope, root)
	if e != nil || len(marks) != 9 {
		t.Fatalf("reopen %d %v", len(marks), e)
	}
	for _, other := range []reviewScope{
		{Endpoint: "http://other", Host: scope.Host, Thread: scope.Thread, Workspace: scope.Workspace, Root: scope.Root},
		{Endpoint: scope.Endpoint, Host: "remote", Thread: scope.Thread, Workspace: scope.Workspace, Root: scope.Root},
		{Endpoint: scope.Endpoint, Host: scope.Host, Thread: "chat2", Workspace: scope.Workspace, Root: scope.Root},
		{Endpoint: scope.Endpoint, Host: scope.Host, Thread: scope.Thread, Workspace: scope.Workspace, Root: scope.Root + "-worktree"},
	} {
		if x, e := reopened.view(other, root); e != nil || len(x) != 0 {
			t.Fatalf("scope leak %v %v", x, e)
		}
	}
	// Same row count and final record, changed earlier payload and same tool ID.
	chs[0].NewString = "corrected first edit"
	updated := changesTreeRaw(chs)
	st.parse(updated)
	revised := changeTreeBuild(st, changesTreeRoot)
	marks, e = reopened.view(scope, revised)
	if e != nil || len(marks) != 8 || marks[changeFileKey(chs[0].FilePath)] != "" {
		t.Fatalf("revision not invalidated %v %v", marks, e)
	}
	st.parse(raw)
	reverted := changeTreeBuild(st, changesTreeRoot)
	marks, e = (&changeMarkStore{path: path}).view(scope, reverted)
	if e != nil || len(marks) != 8 {
		t.Fatalf("stale review reappeared %v %v", marks, e)
	}
	// A storage failure never publishes a claimed checkbox success.
	reopened.path = filepath.Join(path, "blocked")
	if _, e := reopened.toggle(scope, root, false); e == nil {
		t.Fatal("storage failure reported success")
	}
	if len(reopened.marks[changeScopeKey(scope)]) != 8 {
		t.Fatal("failed save modified current state")
	}

}

func TestSideDiffChangesTreeNative(t *testing.T) {
	t.Setenv("ALMA_NATIVE_PREFS", filepath.Join(t.TempDir(), "ui-prefs.json"))
	a, s, _ := reviewNativeFixture(t)
	s.wsPath = changesTreeRoot
	s.fileWrites = changesTreeRaw(changesTreeFixture())
	s.diff = artDiffState{thread: s.threadID, loaded: true, expanded: map[string]bool{}, diffs: map[string]*artDiffResult{}, nextAt: time.Now().Add(time.Hour)}
	p := theme.Light()
	width := float32(430)
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Background(p.Background).Children(func() { ui.Column(c).Width(width).FillHeight().Children(func() { a.artChangesTab(c, p, s) }) })
		a.sideDiffOverlay(c, p)
	}, 430, 790)
	tt.Frame()
	sideDiffNeed(t, tt, "0/9 reviewed")
	sideDiffNeed(t, tt, "desktop-native/internal/app")
	sideDiffNeed(t, tt, "Relative paths")
	path := changesTreeFixture()[0].FilePath
	sideDiffClick(t, tt, "Review "+path)
	sideDiffNeed(t, tt, "1/9 reviewed")
	if a.sideDiff != nil {
		t.Fatal("checkbox opened comparison")
	}
	artThumbShot(t, tt, "changes-tree-mixed")
	sideDiffClick(t, tt, "Toggle folder desktop-native/internal/app")
	if tt.HasText(path) {
		t.Fatal("collapsed folder still shows its file")
	}
	sideDiffClick(t, tt, "Review folder desktop-native/internal/app")
	sideDiffNeed(t, tt, "3/9 reviewed")
	sideDiffClick(t, tt, "Toggle folder desktop-native/internal/app")
	sideDiffClick(t, tt, path)
	if a.sideDiff == nil || len(a.sideDiff.records) != 2 {
		t.Fatalf("same file lost history: %+v", a.sideDiff)
	}
	a.sideDiffClose()
	tt.Frame()
	sideDiffClick(t, tt, "Hide reviewed")
	if tt.HasText(path) {
		t.Fatal("reviewed file still visible")
	}
	sideDiffNeed(t, tt, "3/9 reviewed")
	artThumbShot(t, tt, "changes-tree-unreviewed")
	sideDiffClick(t, tt, "Review all files")
	sideDiffNeed(t, tt, "9/9 reviewed")
	sideDiffNeed(t, tt, "All files reviewed")
	artThumbShot(t, tt, "changes-tree-completed")
	sideDiffClick(t, tt, "Show reviewed")
	sideDiffNeed(t, tt, "9/9 reviewed")
	// No staging, copy or comments. Change an early record without changing
	// final record: one file returns to unread immediately.
	chs := changesTreeFixture()
	chs[0].NewString = "updated"
	s.fileWrites = changesTreeRaw(chs)
	tt.Frame()
	sideDiffNeed(t, tt, "8/9 reviewed")
	width = 270
	tt.SetSize(270, 790)
	tt.Frame()
	tt.Frame()
	sideDiffNeed(t, tt, "8/9 reviewed")
	artThumbShot(t, tt, "changes-tree-narrow")
	p = theme.Dark()
	tt.Frame()
	artThumbShot(t, tt, "changes-tree-narrow-dark")
	// Same chat/workspace names on a different host/worktree cannot inherit.
	s.wsRemoteHostID = "another-host"
	tt.Frame()
	sideDiffNeed(t, tt, "0/9 reviewed")
	s.wsRemoteHostID = ""
	tt.Frame()
	sideDiffNeed(t, tt, "8/9 reviewed")
}

func TestSideDiffChangesTreeVirtual(t *testing.T) {
	t.Setenv("ALMA_NATIVE_PREFS", filepath.Join(t.TempDir(), "ui-prefs.json"))
	a, s, _ := reviewNativeFixture(t)
	var chs []artDiffChange
	for i := 0; i < 1200; i++ {
		chs = append(chs, artDiffChange{Type: "write", FilePath: fmt.Sprintf("/demo/worktree/src/f%04d.go", i), Content: "package x", ToolCallID: fmt.Sprint(i)})
	}
	s.fileWrites = changesTreeRaw(chs)
	s.diff = artDiffState{thread: s.threadID, loaded: true, expanded: map[string]bool{}, diffs: map[string]*artDiffResult{}, nextAt: time.Now().Add(time.Hour)}
	p := theme.Light()
	tt := ui.NewTester(func(c *ui.Context) { ui.Column(c).Fill().Children(func() { a.artChangesTab(c, p, s) }) }, 360, 500)
	tt.Frame()
	if s.diff.tree.built > 50 || s.diff.tree.root.count != 1200 {
		t.Fatalf("virtualization built=%d files=%d", s.diff.tree.built, s.diff.tree.root.count)
	}
	s.diff.sc.Y = 28 * 1100
	tt.Frame()
	tt.Frame()
	if s.diff.tree.built > 50 || !tt.HasText("f1100.go") {
		t.Fatalf("scroll not virtualized: %d, %v", s.diff.tree.built, tt.Texts())
	}
}

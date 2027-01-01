package app

import (
	"errors"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

func reviewTestStore(t *testing.T) *reviewStore {
	t.Helper()
	return &reviewStore{path: filepath.Join(t.TempDir(), "review-drafts.json"), write: reviewAtomicWrite}
}
func reviewTestCount(t *testing.T, s *reviewStore, scope reviewScope, n int) []reviewItem {
	t.Helper()
	items, err := s.list(scope)
	if err != nil || len(items) != n {
		t.Fatalf("review count=%d want=%d err=%v", len(items), n, err)
	}
	return items
}
func reviewTestSave(t *testing.T, s *reviewStore, item reviewItem) {
	t.Helper()
	if err := s.save(item); err != nil {
		t.Fatal(err)
	}
}

func TestDesktopReviewStoreCopy(t *testing.T) {
	s := reviewTestStore(t)
	scope := reviewScope{"https://host-a", "host-a|", "thread-a", "workspace-a", "/repo"}
	item := reviewItem{Scope: scope, Anchor: reviewFileAnchor("src/foo.ts", "sha-a", "  α\nβ", 1, 2), Comment: "Fix the behavior"}
	reviewTestSave(t, s, item)
	other := item
	other.Scope.Thread = "thread-b"
	reviewTestSave(t, s, other)
	for i := 0; i < 4; i++ {
		other = item
		switch i {
		case 0:
			other.Scope.Endpoint = "https://host-b"
		case 1:
			other.Scope.Host = "host-b|"
		case 2:
			other.Scope.Workspace = "workspace-b"
		case 3:
			other.Scope.Root = "/repo-worktree"
		}
		reviewTestSave(t, s, other)
	}
	// File is real and reloading it restores only the original scope.
	reload := &reviewStore{path: s.path, write: reviewAtomicWrite}
	original := reviewTestCount(t, reload, scope, 1)[0]
	if original.Anchor.Excerpt != "  α\nβ" {
		t.Fatalf("original text lost: %+v", original)
	}
	denied := errors.New("clipboard busy")
	n, removed, err := s.copyAll(scope, func(string) error { return denied })
	if n != 0 || len(removed) != 0 || !errors.Is(err, denied) {
		t.Fatal(n, removed, err)
	}
	reviewTestCount(t, s, scope, 1)
	var copied string
	n, removed, err = s.copyAll(scope, func(data string) error {
		copied = data
		newItem := item
		newItem.Anchor.Path = "src/later.ts"
		newItem.Comment = "Created during copy"
		reviewTestSave(t, s, newItem)
		return nil
	})
	if n != 1 || len(removed) != 1 || err != nil {
		t.Fatal(n, removed, err)
	}
	if !strings.Contains(copied, "src/foo.ts:L1–2 [File]") || strings.Contains(copied, "later.ts") {
		t.Fatal(copied)
	}
	reviewTestCount(t, s, scope, 1)
	before := copied
	if err := s.restore(removed); err != nil {
		t.Fatal(err)
	}
	if before != copied {
		t.Fatal("undo modified clipboard")
	}
	reviewTestCount(t, s, scope, 2)
	// A stale copy cannot remove a freshly restored/edited review.
	if got, err := s.remove(removed); err != nil || len(got) > 0 {
		t.Fatalf("old revision removed restored note: %v %v", got, err)
	}
	for i := 0; i < 4; i++ {
		other = item
		switch i {
		case 0:
			other.Scope.Endpoint = "https://host-b"
		case 1:
			other.Scope.Host = "host-b|"
		case 2:
			other.Scope.Workspace = "workspace-b"
		case 3:
			other.Scope.Root = "/repo-worktree"
		}
		reviewTestCount(t, s, other.Scope, 1)
	}
	other.Scope = scope
	other.Scope.Thread = "thread-b"
	reviewTestCount(t, s, other.Scope, 1)
	// Failed cleanup after a successful Clipboard.Write is not silently lost.
	s.write = func(string, []byte) error { return errors.New("disk full") }
	n, removed, err = s.copyAll(scope, func(string) error { return nil })
	if n != 2 || len(removed) != 0 || err == nil {
		t.Fatal(n, removed, err)
	}
	reviewTestCount(t, s, scope, 2)
}

func TestDesktopReviewSnapshotAndRevision(t *testing.T) {
	s := reviewTestStore(t)
	scope := reviewScope{"local", "|", "chat", "ws", "/repo"}
	a := reviewFileAnchor("file.ts", "sha", "a\nb\nc", 2, 2)
	reviewTestSave(t, s, reviewItem{Scope: scope, Anchor: a, Comment: "Fix b"})
	items := reviewTestCount(t, s, scope, 1)
	a.Snapshot = "new-sha"
	a2 := a
	a2.Path = "other.ts"
	if err := s.observe(scope, a2); err != nil {
		t.Fatal(err)
	}
	if reviewTestCount(t, s, scope, 1)[0].Stale {
		t.Fatal("unrelated file marked stale")
	}
	if err := s.observe(scope, a); err != nil {
		t.Fatal(err)
	}
	stale := reviewTestCount(t, s, scope, 1)[0]
	if !stale.Stale || stale.Anchor.Excerpt != "b" || stale.Anchor.Snapshot != "sha" || stale.Revision <= items[0].Revision {
		t.Fatal(stale)
	}
	if removed, err := s.remove(items); err != nil || len(removed) != 0 {
		t.Fatalf("obsolete revision unexpectedly removed")
	}
	if !strings.Contains(reviewPayload([]reviewItem{stale}), "older snapshot") {
		t.Fatal("missing stale label")
	}
}

func TestDesktopReviewDiffAnchors(t *testing.T) {
	patch := "diff --git a/src/a.ts b/src/a.ts\n--- a/src/a.ts\n+++ b/src/a.ts\n@@ -10,4 +20,3 @@\n keep\n-old1\n-old2\n+new1\n end\n"
	f := artGParseSingle(patch)
	d := sideDiffGit("src/a.ts", "Git working tree · supplied hunks", "Index", "Working tree", &f)
	state := &sideDiffState{doc: d, reviewAnchor: reviewAnchor{Path: d.path, Source: d.scope, Snapshot: reviewDiffSnapshot(d)}}
	old := reviewDiffSelection(state, d.rows, 0, len(d.rows)-1, true)
	next := reviewDiffSelection(state, d.unified, 0, len(d.unified)-1, false)
	if !old.valid() || old.Start != 10 || old.End != 13 || old.Side != "Before" || !strings.Contains(old.Excerpt, "old2") {
		t.Fatalf("bad old anchor %+v", old)
	}
	if !next.valid() || next.Start != 20 || next.End != 22 || next.Side != "After" || !strings.Contains(next.Excerpt, "new1") {
		t.Fatalf("bad new anchor %+v", next)
	}
	oldUnified := reviewDiffSelection(state, d.unified, 0, len(d.unified)-1, true)
	if oldUnified != old {
		t.Fatalf("mode changed original anchor: %+v vs %+v", oldUnified, old)
	}
}

func reviewNativeFixture(t *testing.T) (*App, *artState, reviewScope) {
	t.Helper()
	t.Setenv("ALMA_LITE", "1")
	a := New()
	t.Cleanup(a.Close)
	a.current = "review-chat"
	ws := "review-workspace"
	a.threads = []api.Thread{{ID: a.current, WorkspaceID: &ws}}
	a.client = api.NewClient("http://127.0.0.1:1")
	a.sb.workspaces = []api.Workspace{{ID: ws, Path: "/demo/worktree"}}
	s := a.artS()
	s.threadID, s.wsID, s.wsPath = a.current, ws, "/demo/worktree"
	a.review.store = reviewTestStore(t)
	scope := a.reviewScopeFor(a.current)
	if !scope.valid() {
		t.Fatalf("fixture scope not bound %+v", scope)
	}
	return a, s, scope
}

func reviewNativeSave(t *testing.T, tt *ui.Tester, message string) {
	t.Helper()
	sideDiffClick(t, tt, "Review comment")
	tt.Type(message)
	tt.Frame()
	sideDiffClick(t, tt, "Save review")
}

func TestDesktopReviewNativeFlow(t *testing.T) {
	a, s, scope := reviewNativeFixture(t)
	p := theme.Light()
	old, next := sideDiffFixtureText()
	s.files.view = artFileView{path: "src/config.ts", kind: artKindText, content: &api.ArtFileContent{Content: "export const retries = 4;\nexport const timeout = 10;\n"}}
	var clipboard string
	a.review.clipboard = func(text string) error { clipboard = text; return nil }
	a.sideDiffOpen(sideDiffSnapshot("src/http/request.ts", "Recorded change · relative line numbers", old, next, 1, nil))
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Background(p.Background).Children(func() {
			ui.Row(c).FillWidth().Grow(1).Children(func() {
				ui.Column(c).Grow(1).FillHeight().Padding(16).Gap(10).Children(func() {
					ui.Text(c, "Review HTTP request").FontSize(20).TextColor(p.Foreground)
					ui.Text(c, "Agent: Updated the request utilities.").TextColor(p.MutedForeground)
					ui.Box(c).Grow(1)
					a.reviewQueue(c, p, a.reviewScopeFor(a.current))
					ui.Text(c, "Ask anything…").TextColor(p.MutedForeground).Padding(15).FillWidth().Border(1, p.Border).Radius(10)
				})
				ui.Column(c).Width(480).FillHeight().Children(func() { a.artPreview(c, p, s) })
			})
		})
		a.sideDiffOverlay(c, p)
		a.reviewOverlay(c, p)
		a.toaster(c, p)
	}, 1200, 800)
	sideDiffClick(t, tt, "Add review on Before line 3")
	if a.review.edit == nil || a.review.edit.Anchor.Side != "Before" {
		t.Fatal("gutter did not open old-side review")
	}
	artThumbShot(t, tt, "desktop-review-diff-editor")
	// Cancel leaves no review in the queue.
	sideDiffClick(t, tt, "Cancel")
	reviewTestCount(t, a.reviewStore(), scope, 0)
	sideDiffClick(t, tt, "Add review on Before line 3")
	reviewNativeSave(t, tt, "Preserve the original timeout contract.")
	reviewTestCount(t, a.reviewStore(), scope, 1)
	sideDiffNeed(t, tt, "Edit review on Before line 3")
	artThumbShot(t, tt, "desktop-review-diff-saved")
	sideDiffClick(t, tt, "Select Before line 3")
	end := sideDiffNeed(t, tt, "Select Before line 4")
	tt.ClickAtWith(ui.Shift, end.X+end.W/2, end.Y+end.H/2)
	tt.Frame()
	sideDiffClick(t, tt, "Review")
	if a.review.edit == nil || a.review.edit.Anchor.Start != 3 || a.review.edit.Anchor.End != 4 || a.review.edit.Anchor.Side != "Before" {
		t.Fatalf("wrong range: %+v", a.review.edit)
	}
	sideDiffClick(t, tt, "Cancel")
	sideDiffClick(t, tt, "Close")
	if a.sideDiff != nil || a.review.edit != nil {
		t.Fatalf("diff or review modal remains open")
	}
	// A successful save toast can cover the very top of a narrow file
	// pane. Let it leave before targeting that pane's second gutter.
	tt.Advance(6 * time.Second)
	tt.Frame()
	artThumbShot(t, tt, "desktop-review-file-entry")
	r := sideDiffNeed(t, tt, "Add review on File line 2")
	tt.Move(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	sideDiffClick(t, tt, "Add review on File line 2")
	if a.review.edit == nil || a.review.edit.Anchor.Path != "src/config.ts" {
		t.Fatalf("ordinary file did not open review: %+v scope=%+v label rect=%+v", a.review.edit, a.reviewScopeFile(s), r)
	}
	artThumbShot(t, tt, "desktop-review-file-editor")
	reviewNativeSave(t, tt, "Make timeout configurable.")
	reviewTestCount(t, a.reviewStore(), scope, 2)
	// The ordinary source preview's existing selection popup must keep
	// line selections/Quote behavior while offering Review.
	l1 := sideDiffNeed(t, tt, "export const retries = 4;")
	l2 := sideDiffNeed(t, tt, "export const timeout = 10;")
	tt.Press(l1.X+2, l1.Y+l1.H/2)
	tt.Move(l2.X+l2.W-1, l2.Y+l2.H/2)
	tt.Release(l2.X+l2.W-1, l2.Y+l2.H/2)
	tt.Frame()
	sideDiffNeed(t, tt, "Quote selection")
	sideDiffClick(t, tt, "Review")
	if a.review.edit == nil || a.review.edit.Anchor.Start != 1 || a.review.edit.Anchor.End != 2 {
		t.Fatalf("wrong source range: %+v", a.review.edit)
	}
	sideDiffClick(t, tt, "Cancel")
	sideDiffClick(t, tt, "Review 2 ▾")
	artThumbShot(t, tt, "desktop-review-queue")
	sideDiffClick(t, tt, "Copy all")
	reviewTestCount(t, a.reviewStore(), scope, 0)
	if !strings.Contains(clipboard, "Preserve the original timeout contract") || !strings.Contains(clipboard, "Make timeout configurable") {
		t.Fatal(clipboard)
	}
	artThumbShot(t, tt, "desktop-review-copied")
	sideDiffClick(t, tt, "Undo clear")
	reviewTestCount(t, a.reviewStore(), scope, 2)
}

func TestDesktopReviewSideDockExcluded(t *testing.T) {
	a, _, _ := reviewNativeFixture(t)
	a.rc.dock = true
	if a.reviewScopeFor(a.current).valid() {
		t.Fatal("side chat must not offer review without its editor")
	}
	a.rc.dock = false
}

func TestDesktopReviewNativeNarrow(t *testing.T) {
	a, _, scope := reviewNativeFixture(t)
	p := theme.Dark()
	a.sideDiffOpen(sideDiffSnapshot("src/a.ts", "Recorded change · relative line numbers", "a\nold\nlast\n", "a\nnew\nlast\n", 1, nil))
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Box(c).Fill().Background(p.Background)
		a.sideDiffOverlay(c, p)
		a.reviewOverlay(c, p)
	}, 480, 700)
	sideDiffNeed(t, tt, "Unified · narrow")
	sideDiffClick(t, tt, "Add review on After line 2")
	if a.review.edit == nil || a.review.edit.Anchor.Side != "After" {
		t.Fatal("narrow review didn't retain after side")
	}
	reviewNativeSave(t, tt, "Check the new value.")
	reviewTestCount(t, a.reviewStore(), scope, 1)
	artThumbShot(t, tt, "desktop-review-narrow")
}

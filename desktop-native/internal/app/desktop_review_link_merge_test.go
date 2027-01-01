package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/herdr"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

// These are part of the existing SideDiff desktop CI fence: verify the
// actual link menu/open-file route into the same Review viewer, rather than
// populating its content directly. No extra native CI build is required.
func TestSideDiffDesktopReviewLinkedSource(t *testing.T) {
	a, s, _ := reviewNativeFixture(t)
	t.Setenv("ALMA_NATIVE_PREFS", filepath.Join(t.TempDir(), "prefs.json"))
	i18n.SetLanguage("en")
	t.Cleanup(func() { i18n.SetLanguage("en") })
	const path = "src/config.ts"
	const source = "export const retries = 4;\nexport const timeout = 10;\nexport const enabled = true;\n"
	root := t.TempDir()
	abs := filepath.Join(root, filepath.FromSlash(path))
	if err := os.MkdirAll(filepath.Dir(abs), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(abs, []byte(source), 0600); err != nil {
		t.Fatal(err)
	}

	s.wsPath = root
	a.sb.workspaces[0].Path = root
	a.cv.ws = map[string]*cvWorkspace{s.wsID: {loaded: true, w: &api.CVWorkspace{ID: s.wsID, Path: root}}}
	s.files.loaded = true
	s.files.tree = []*api.ArtFileNode{{Name: "src", Path: "src", Type: "directory", Children: []*api.ArtFileNode{{Name: "config.ts", Path: path, Type: "file"}}}}
	pump := remotePreviewPump(t, a)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.URL.Path == "/api/workspaces/"+s.wsID+"/files/"+path {
			_ = json.NewEncoder(w).Encode(api.ArtFileContent{Path: path, Content: source, Language: "typescript", Size: int64(len(source))})
		} else {
			_, _ = w.Write([]byte("{}"))
		}
	}))
	t.Cleanup(server.Close)
	a.client = api.NewClient(server.URL)
	scope := a.reviewScopeFor(a.current)
	if !scope.valid() {
		t.Fatal("local workspace not bound to review scope")
	}
	var clipboard string
	a.review.clipboard = func(text string) error { clipboard = text; return nil }
	p := theme.Light()

	// The code link's explicit local source preview menu keeps the line
	// passed through the link target, even when its absolute path changes
	// into a workspace-relative Files path while opening.
	menu, ok := a.hdcFileLinkMenu(hdcMenuLink(abs, 3, 0))
	if !ok {
		t.Fatal("no local link menu")
	}
	preview := false
	for _, item := range menu {
		if item.Label == "Preview source in D-Alma" {
			item.Run()
			preview = true
			break
		}
	}
	if !preview {
		t.Fatalf("no local source preview in %+v", menu)
	}
	pump()
	if !s.open || s.files.gotoLine != 3 {
		t.Fatalf("source preview lost location: open=%v line=%d", s.open, s.files.gotoLine)
	}
	a.artOpenPending(s)
	artConvWait(t, "local code from workspace server", func() bool {
		pump()
		return s.files.view.path == path && !s.files.view.loading && s.files.view.content != nil
	})
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Background(p.Background).Children(func() {
			ui.Column(c).Grow(1).FillWidth().Children(func() { a.artPreview(c, p, s) })
			a.reviewQueue(c, p, a.reviewScopeFor(a.current))
		})
		a.reviewOverlay(c, p)
		a.toaster(c, p)
	}, 900, 650)
	if s.files.flashLine != 3 {
		t.Fatalf("expected flash at requested line 3: goto=%d flash=%d", s.files.gotoLine, s.files.flashLine)
	}
	sideDiffClick(t, tt, "Add review on File line 3")
	if item := a.review.edit; item == nil || item.Anchor.Path != path || item.Anchor.Start != 3 || !strings.Contains(item.Anchor.Excerpt, "enabled") {
		t.Fatalf("wrong preview review anchor: %+v", item)
	}
	reviewNativeSave(t, tt, "Review the enabled flag.")
	sideDiffClick(t, tt, "Copy all")
	reviewTestCount(t, a.reviewStore(), scope, 0)
	if !strings.Contains(clipboard, "src/config.ts:L3 [File]") || !strings.Contains(clipboard, "Review the enabled flag.") {
		t.Fatal(clipboard)
	}

	// Main Alma Chat code links already use Preview in sidebar; its
	// existing menu must remain intact, and lead to the same Review
	// workflow with the line the message originally named.
	menu, ok = a.tsFileRefMenu(tsFileRefScheme + path + ":2")
	if !ok || len(menu) == 0 || menu[0].Label != "Preview in sidebar" {
		t.Fatalf("main Chat source menu: %+v", menu)
	}
	// Let the previous Copy toast expire *before* opening the link.
	// Advancing afterwards expires the transient source-line flash too.
	tt.Advance(6 * time.Second)
	tt.Frame()
	menu[0].Run()
	pump()
	if s.files.gotoPath != path || s.files.gotoLine != 2 {
		t.Fatalf("main Chat link target=%q:%d", s.files.gotoPath, s.files.gotoLine)
	}
	tt.Frame()
	if s.files.flashLine != 2 {
		t.Fatalf("main Chat source location = %d", s.files.flashLine)
	}
	sideDiffClick(t, tt, "Add review on File line 2")
	if item := a.review.edit; item == nil || item.Anchor.Path != path || item.Anchor.Start != 2 || !strings.Contains(item.Anchor.Excerpt, "timeout") {
		t.Fatalf("wrong main Chat review: %+v", item)
	}
	reviewNativeSave(t, tt, "Review the timeout.")
	sideDiffClick(t, tt, "Copy all")
	reviewTestCount(t, a.reviewStore(), scope, 0)
	if !strings.Contains(clipboard, "src/config.ts:L2 [File]") || !strings.Contains(clipboard, "Review the timeout.") {
		t.Fatal(clipboard)
	}
}

// A mesh file's menu must be selected by upstream sel.far(), never the
// local Review-specific menu. It reads the other computer's Alma's file
// and cannot claim a local-worktree review queue.
func TestSideDiffDesktopReviewFarLink(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	i18n.SetLanguage("en")
	t.Cleanup(func() { i18n.SetLanguage("en") })
	rig := newHdFarRig(t)
	sel := &hdcSel{HostID: "local", Machine: "mac2", Pane: herdr.ChatPane{ID: "p1", Cwd: hdFarTestDir}}
	a, s, pump := hdFarApp(t, rig.URL, sel)
	t.Cleanup(a.Close)
	a.review.store = reviewTestStore(t)
	local := reviewScope{Endpoint: rig.URL, Host: "|", Thread: "local-chat", Workspace: "local-ws", Root: "/local"}
	reviewTestSave(t, a.reviewStore(), reviewItem{Scope: local, Anchor: reviewFileAnchor("local.go", "sha", "local", 1, 1), Comment: "local only"})
	a.artHdBind(artHdOwnerOf(sel))
	artConvWait(t, "remote dock workspace", func() bool { pump(); return a.artReady() })
	menu, ok := a.hdcFileLinkMenu(hdcMenuLink(hdFarTestDir+"/main.go", 1, 0))
	if !ok || len(menu) == 0 || menu[0].Label != "Preview in sidebar" {
		t.Fatalf("remote source link menu = %+v", menu)
	}
	for _, item := range menu {
		if item.Label == "Preview source in D-Alma" {
			t.Fatal("remote file entered local Review menu")
		}
	}
	menu[0].Run()
	pump()
	artConvWait(t, "remote source on mac2", func() bool {
		pump()
		a.artOpenPending(s)
		pump()
		return s.files.view.path == "main.go" && !s.files.view.loading && s.files.view.content != nil
	})
	if s.client == nil || !s.client.Remote || s.client.Base != rig.URL+"/api/herdr/machine-alma/mac2" || rig.got("mac2 /api/workspaces/ws-mac2/files/main.go") == 0 || rig.got("/api/workspaces/ws-mac2/files/main.go") != 0 {
		t.Fatalf("incorrect remote source host: %+v", s.client)
	}
	if s.files.gotoLine != 1 {
		t.Fatalf("remote requested line lost: %d", s.files.gotoLine)
	}
	if a.reviewScopeFile(s).valid() {
		t.Fatal("remote Herdr pane acquired a local Chat review scope")
	}
	reviewTestCount(t, a.reviewStore(), local, 1)
}

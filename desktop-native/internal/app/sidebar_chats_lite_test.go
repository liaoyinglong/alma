package app

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
)

func TestLiteCollaborationUnifiedChats(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	a, _ := liveApp()
	a.nw.scope = &nwScope{} // isolated view scope; no host preferences
	a.settingsTree = map[string]any{}
	a.sidebarMode = "project"
	a.sidebarShown = true
	a.sb.projFilter = map[string]uint8{}
	a.sb.workspaces = []api.Workspace{
		{ID: "builtin", Name: "Default", IsDefault: true},
		{ID: "real", Name: "Default"},
		{ID: "renamed", Name: "Renamed default", IsDefault: true},
		{ID: "remote", Name: "Remote default", IsDefault: true, RemoteHostID: new(string)},
		{ID: "p1", Name: "Website"},
	}
	str := func(s string) *string { return &s }
	now := time.Now().UTC().Format(time.RFC3339)
	a.threads = []api.Thread{
		{ID: "normal", Title: "Built-in conversation", WorkspaceID: str("builtin"), UpdatedAt: now},
		{ID: "unassigned", Title: "No-folder conversation", UpdatedAt: now},
		{ID: "missing", Title: "Former-folder conversation", WorkspaceID: str("deleted"), UpdatedAt: now},
		{ID: "real", Title: "User project conversation", WorkspaceID: str("real"), UpdatedAt: now},
		{ID: "renamed", Title: "Renamed project conversation", WorkspaceID: str("renamed"), UpdatedAt: now},
		{ID: "remote", Title: "Remote project conversation", WorkspaceID: str("remote"), UpdatedAt: now},
	}
	a.current = "normal"
	a.sbTouch()
	a.sbProjBuild()
	var chats []string
	names := map[string]string{}
	for _, g := range a.sb.proj.groups {
		names[g.id] = g.name
		if g.name == "Chats" {
			for _, i := range g.threads {
				chats = append(chats, a.sbThread(i).ID)
			}
		}
	}
	slices.Sort(chats)
	if names["builtin"] != "Chats" || names["real"] != "Default" || names["renamed"] != "Renamed default" || names["remote"] != "Remote default" || names[sbUncat] != "" || !slices.Equal(chats, []string{"missing", "normal", "unassigned"}) {
		t.Fatalf("groups=%v chats=%v", names, chats)
	}
	if got := a.ux42Items("Chats"); !slices.Equal(got, []string{"builtin"}) {
		t.Fatalf("scope search produced %q", got)
	}
	// Chats is the visible name; the old localized name stays searchable.
	for _, alias := range []struct{ lang, query string }{{"en", "Uncategorized"}, {"zh", "未分类"}} {
		t.Run("legacy scope search "+alias.lang, func(t *testing.T) {
			prev := i18n.Language()
			defer i18n.SetLanguage(prev)
			i18n.SetLanguage(alias.lang)
			if got := a.ux42Items(alias.query); !slices.Equal(got, []string{"builtin"}) {
				t.Fatalf("search %q produced %q", alias.query, got)
			}
		})
	}
	ids := a.ux42Items("")
	if slices.Contains(ids, sbUncat) || !slices.Contains(ids, "real") || !slices.Contains(ids, "renamed") || !slices.Contains(ids, "remote") {
		t.Fatalf("scope picker duplicate/lost entry %q", ids)
	}
	// The legacy persisted Uncategorized scope and default both include
	// just the same three conversations without changing their IDs.
	for _, scope := range []string{"builtin", sbUncat} {
		a.ux39Set(scope)
		if a.ux39ScopeKey() != "builtin" || a.ux39Active() != "builtin" || a.ux42Label() != "Chats" {
			t.Fatalf("scope = %q label=%q", a.ux39ScopeKey(), a.ux42Label())
		}
		for _, id := range []string{"normal", "unassigned", "missing"} {
			if a.ux39Out(a.threadByID(id), a.ux39ScopeKey()) {
				t.Fatalf("%s outside Chats", id)
			}
		}
		if !a.ux39Out(a.threadByID("real"), a.ux39ScopeKey()) {
			t.Fatal("user project escaped filter")
		}
	}
	// New Chat starts in the existing real workspace, not a display alias.
	a.newChat()
	if got := a.cmpWsSelection("").id; got != "builtin" {
		t.Fatalf("new chat targeted %q", got)
	}
	a.current = "normal"
	for _, w := range a.mvProjects() {
		if w.ID == "builtin" {
			t.Fatal("duplicate Default move destination")
		}
	}
	if a.mvInProject(a.threadByID("normal")) || !a.mvInProject(a.threadByID("real")) {
		t.Fatal("move-to-Chats semantics incorrect")
	}
	a.ux39Set("")
	a.sbTouch()
	tt := ui.NewTester(a.View, 1100, 760)
	for i := 0; i < 30; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	sidebarRows := func() []ui.Rect {
		var out []ui.Rect
		for _, rect := range sbRowsOf(tt, "Chats") {
			if rect.X < a.sb.width {
				out = append(out, rect)
			}
		}
		return out
	}
	if len(sidebarRows()) != 1 || tt.HasText("Uncategorized") || !tt.HasText("Built-in conversation") || !tt.HasText("No-folder conversation") {
		t.Fatalf("unified sidebar missing: %q", tt.Texts())
	}
	if dir := os.Getenv("ALMA_LITE_UI_SHOTS"); dir != "" {
		tt.SetRendering(true)
		tt.Frame()
		f, e := os.Create(filepath.Join(dir, "unified-chats.png"))
		if e != nil {
			t.Fatal(e)
		}
		if e = png.Encode(f, tt.Image()); e != nil {
			f.Close()
			t.Fatal(e)
		}
		if e = f.Close(); e != nil {
			t.Fatal(e)
		}
		tt.SetRendering(false)
	}
	a.handleEvent(ev("thread_generating", map[string]any{"id": "unassigned", "isGenerating": true}))
	// The live Running shortcut also has a Chats project label at its
	// right edge. Render the event first, then click the actual project
	// header (last matching sidebar row, below the status group).
	for i := 0; i < 30; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	rows := sidebarRows()
	if len(rows) == 0 {
		t.Fatal("Chats group not found for fold")
	}
	row := rows[len(rows)-1]
	tt.ClickAt(row.X+row.W/2, row.Y+row.H/2)
	for i := 0; i < 30; i++ {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if !a.sb.projCollapsed["builtin"] || !tt.HasText("Built-in conversation") {
		t.Fatalf("combined fold didn't preserve the open chat: %q", tt.Texts())
	}
	if a.threadByID("normal").WorkspaceID == nil || *a.threadByID("normal").WorkspaceID != "builtin" || a.threadByID("unassigned").WorkspaceID != nil || *a.threadByID("missing").WorkspaceID != "deleted" {
		t.Fatal("display unification changed workspace IDs")
	}
	archivable := a.ux38ProjectThreads("builtin")
	slices.Sort(archivable)
	if !slices.Equal(archivable, []string{"missing", "normal"}) {
		t.Fatalf("Archive All membership (busy excluded): %q", archivable)
	}
	a.unread["missing"] = true
	if unread := a.ux42Unread(); !unread["builtin"] || !unread[sbUncat] {
		t.Fatalf("unread alias lost: %v", unread)
	}
	// With no eligible built-in default the no-project group is still Chats.
	a.sb.workspaces = a.sb.workspaces[1:]
	a.sbTouch()
	if a.liteChatsDefault() != nil || !slices.Equal(a.ux42Items("Chats"), []string{sbUncat}) || a.scopeThreadProject(a.threadByID("unassigned")) != sbUncat {
		t.Fatal("no-default scope fallback")
	}
}

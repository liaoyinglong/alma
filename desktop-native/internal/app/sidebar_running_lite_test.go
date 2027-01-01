package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"github.com/yetone/alma/desktop-native/internal/api"
)

func TestLiteCollaborationRunningSidebar(t *testing.T) {
	for _, retro := range []bool{false, true} {
		name := "modern"
		if retro {
			name = "retro"
		}
		t.Run(name, func(t *testing.T) {
			a, tt := sbStatusApp(t)
			t.Setenv("ALMA_LITE", "1")
			a.sb.proj.statusFold = sbStatusFold{read: true}
			a.sb.projCollapsed["p1"], a.sb.projCollapsed["p2"] = true, true
			if retro {
				a.themeSetting = "light"
				a.settingsTree = map[string]any{"general": map[string]any{"theme": "light"}, "themeConfig": map[string]any{"lightTheme": "poi-light"}}
			}
			a.sbTouch()
			a.sb.proj.rev++
			sbStatusFrames(tt)
			if w3On() != retro {
				t.Fatalf("retro theme active = %v, want %v", w3On(), retro)
			}
			if tt.HasText("Running") || tt.HasText("Chat 5") {
				t.Fatalf("idle collapsed tree has active rows: %q", tt.Texts())
			}
			// A socket snapshot gives the initial true state, including the
			// currently open conversation. A subsequent event starts another.
			a.handleEvent(ev("generating_snapshot", map[string]any{"ids": []string{"c0", "c6"}}))
			a.handleEvent(ev("thread_generating", map[string]any{"id": "c5", "isGenerating": true}))
			a.msgPend = &msgPendState{approvals: []api.ApprovalRequest{{RequestID: "approval", ThreadID: "c6"}}}
			a.unread["c7"] = true // a finished unread chat is not Running
			sbStatusFrames(tt)
			rows := a.sbStatusRows()
			if len(rows) != 4 || rows[0].t.ID != "c6" || rows[0].kind != sbStNeeds || rows[3].t.ID != "c7" || rows[3].kind != sbStUnread {
				t.Fatalf("unexpected status rows: %+v", rows)
			}
			got := map[string]int{}
			for _, r := range rows {
				got[r.t.ID] = r.kind
			}
			if len(got) != 4 || got["c0"] != sbStRunning || got["c5"] != sbStRunning {
				t.Fatalf("open/other running threads missing: %+v", got)
			}
			run, ok := tt.Find("Running")
			chat, chatOK := tt.Find("Chat 5")
			needs, needsOK := tt.Find("Needs you")
			if !ok || !chatOK || !needsOK || needs.Y >= run.Y || chat.Y <= run.Y || len(sbRowsOf(tt, "Chat 5")) != 1 {
				t.Fatalf("active shortcut missing or duplicated: %q", tt.Texts())
			}
			if dir := os.Getenv("ALMA_LITE_UI_SHOTS"); dir != "" {
				tt.SetRendering(true)
				tt.Frame()
				f, e := os.Create(filepath.Join(dir, "running-sidebar-"+name+".png"))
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
			// Collapse the status group itself, which retains a count; reopen
			// and click the shortcut, which navigates the same thread.
			if e := tt.Click("Running"); e != nil {
				t.Fatal(e)
			}
			sbStatusFrames(tt)
			if tt.HasText("Chat 5") || !a.sbStatusFolds()[sbStRunning] {
				t.Fatal("Running group did not fold")
			}
			if e := tt.Click("Running"); e != nil {
				t.Fatal(e)
			}
			sbStatusFrames(tt)
			// The upstream fold animation and hover action change the row's
			// layout. Let the actual hover settle, then click the title area
			// (not the contextual archive action on the right).
			rs := sbRowsOf(tt, "Chat 5")
			if len(rs) != 1 || rs[0].W <= 0 || rs[0].H <= 0 {
				t.Fatalf("expected one visible reopened running shortcut: %v", rs)
			}
			at := rs[0]
			tt.Move(at.X+min(32, at.W/2), at.Y+at.H/2)
			sbStatusFrames(tt)
			rs = sbRowsOf(tt, "Chat 5")
			if len(rs) != 1 {
				t.Fatalf("shortcut disappeared on hover: %v", rs)
			}
			at = rs[0]
			tt.ClickAt(at.X+min(32, at.W/2), at.Y+at.H/2)
			sbStatusFrames(tt)
			if a.current != "c5" || len(a.threads) != 8 {
				t.Fatalf("shortcut opened %q, threads=%d", a.current, len(a.threads))
			}
			// Approvals take precedence, then the server's actual end/stop
			// transition removes the shortcut (not its underlying conversation).
			a.msgPend.approvals = nil
			a.handleEvent(ev("thread_generating", map[string]any{"id": "c5", "isGenerating": false}))
			a.handleEvent(ev("thread_generating", map[string]any{"id": "c0", "isGenerating": false}))
			a.handleEvent(ev("thread_generating", map[string]any{"id": "c6", "isGenerating": false, "reason": "reset"}))
			sbStatusFrames(tt)
			if tt.HasText("Running") || tt.HasText("Needs you") || len(a.threads) != 8 {
				t.Fatalf("completed/cancelled work remained active: %q", tt.Texts())
			}
		})
	}
}

func TestLiteCollaborationRunningArchiveAndFilters(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	a := New()
	ws := "archived-project"
	a.sb.discovery.picker.prefs.Archived = map[string]bool{ws: true}
	a.threads = []api.Thread{
		{ID: "active", WorkspaceID: &ws, Metadata: []byte(`{"gtdStatus":"archived"}`)},
		{ID: "idle", WorkspaceID: &ws, Metadata: []byte(`{"gtdStatus":"archived"}`)},
		{ID: "unread-in-archived-project", WorkspaceID: &ws},
		{ID: "active", WorkspaceID: &ws}, // defensive dedupe of repeated records
		{ID: "background", Title: "⏰ Cron: Not a sidebar chat"},
	}
	a.unread["idle"] = true
	a.unread["unread-in-archived-project"] = true
	a.handleEvent(ev("generating_snapshot", map[string]any{"ids": []string{"active", "background"}}))
	rows := a.sbStatusRows()
	if len(rows) != 1 || rows[0].t.ID != "active" || rows[0].kind != sbStRunning {
		t.Fatalf("archive/hidden/duplicate rows: %+v", rows)
	}
	a.handleEvent(ev("generating_snapshot", map[string]any{"ids": []string{}}))
	if rows := a.sbStatusRows(); len(rows) != 0 || !a.projectHidden(ws) || !ux38Archived(&a.threads[0]) {
		t.Fatalf("idle archived chat was restored or listed: %+v", rows)
	}
}

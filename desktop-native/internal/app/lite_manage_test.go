package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
)

func TestLiteManagePanel(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	defer i18n.SetLanguage(i18n.Language())
	i18n.SetLanguage("en")
	var writes, compacts atomic.Int32
	var reject atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/threads/t1/context-usage":
			fmt.Fprint(w, `{"totalTokens":500,"contextWindow":1000,"usagePercent":50}`)
		case "/api/threads/t1/compact":
			if r.Method != "POST" {
				t.Errorf("compact method %s", r.Method)
			}
			compacts.Add(1)
			fmt.Fprint(w, `{"success":true}`)
		case "/api/threads/t1":
			fmt.Fprint(w, `{"id":"t1","title":"Hello","messages":[]}`)
		case "/api/lite/main-chat/manage":
			if r.Method == "GET" {
				if r.URL.RawQuery != "threadId=t1" {
					t.Errorf("query %s", r.URL)
				}
			} else {
				var b api.LiteChange
				if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&b) != nil || b.ThreadID != "t1" || b.Revision != fmt.Sprint(writes.Load()) {
					t.Errorf("bad change %+v", b)
				}
				if reject.Load() {
					http.Error(w, "changed", 409)
					return
				}
				switch writes.Add(1) {
				case 1:
					if b.Action != "rotate" || !strings.Contains(b.Summary, "edited") {
						t.Errorf("summary %+v", b)
					}
				case 2:
					if b.Action != "memory" || b.Memory == nil || *b.Memory != "" {
						t.Errorf("clear %+v", b)
					}
				case 3:
					if b.Action != "dream" || b.Memory != nil || b.Summary != "" || b.Settings != nil {
						t.Errorf("dream %+v", b)
					}
				case 4:
					if b.Action != "settings" || b.Settings == nil || *b.Settings != (api.LiteSettings{Enabled: true, Compactions: 5, IdleHours: 8, Dreaming: true}) {
						t.Errorf("settings %+v", b.Settings)
					}
				default:
					t.Errorf("extra write %+v", b)
				}
			}
			fmt.Fprintf(w, `{"threadId":"t1","revision":"%d","session":3,"compactions":2,"memory":"note","preview":"original","history":[{"at":"2026-10-10T10:00:00Z","summary":"earlier summary"}],"settings":{"enabled":false,"dreaming":true,"compactions":3,"idleHours":8}}`, writes.Load())
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	a, _ := liveApp()
	a.sidebarShown, a.sidebarMode = true, "project"
	a.client, a.connected = api.NewClient(srv.URL), true
	a.sb.pers.lite = liteMainChat{id: "t1", ready: true, asked: true}
	queue := make(chan func(), 512)
	a.post = func(f func()) { queue <- f }
	width, height := 1200, 800
	tt := ui.NewTester(a.View, width, height)
	frame := func() {
		for range 4 {
			tt.Frame()
		}
		tt.Advance(300 * time.Millisecond)
		tt.Frame()
	}
	wait := func() {
		t.Helper()
		deadline := time.After(4 * time.Second)
		for a.sb.litePanel != nil && (a.sb.litePanel.busy || a.ctxUsage["t1"] == nil) {
			select {
			case f := <-queue:
				f()
			case <-deadline:
				t.Fatal("request timeout")
			}
		}
		frame()
	}
	click := func(label string) {
		t.Helper()
		rs := tt.FindAll(label)
		if len(rs) == 0 {
			t.Fatalf("missing %s in %v", label, tt.Texts())
		}
		r := rs[len(rs)-1]
		if r.W <= 0 || r.H <= 0 || r.X < 0 || r.Y < 0 || r.X+r.W > float32(width) || r.Y+r.H > float32(height) {
			t.Fatalf("%s outside window %+v", label, r)
		}
		tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
		frame()
	}
	frame()
	click(liteManageTitle())
	wait()
	s := a.sb.litePanel
	if s == nil || !strings.Contains(strings.Join(tt.Texts(), " "), "50.0%") {
		t.Fatalf("missing status %v", tt.Texts())
	}
	click("Preview handoff")
	if s.draft != "original" {
		t.Fatal("missing preview")
	}
	click("Cancel")
	if s.page != "" || writes.Load() != 0 {
		t.Fatal("cancel modified chat")
	}
	click("Preview handoff")
	click("Preview handoff")
	tt.Type("edited")
	frame()
	click("Start next session")
	wait()
	click("Session history")
	if !tt.HasText("earlier summary") {
		t.Fatal("missing history")
	}
	click("Back")
	click("Memory")
	s.draft = ""
	frame()
	click("Save")
	wait()
	click("Organize now")
	wait()
	click("Cancel")
	click("Settings")
	click("Automatic session rotation")
	s.count = "0"
	click("Save")
	if s.notice == "" || s.busy {
		t.Fatal("invalid threshold accepted")
	}
	s.count = "5"
	click("Save")
	wait()
	click(i18n.T("chat.contextUsage.compactNow", "Compact now"))
	wait()
	if compacts.Load() != 1 || writes.Load() != 4 || a.cmpCompacting("t1") {
		t.Fatal("incorrect requests or stuck compaction")
	}
	reject.Store(true)
	click("Memory")
	s.draft = "keep"
	frame()
	click("Save")
	wait()
	if !s.conflict || s.draft != "keep" || !tt.HasText(i18n.T("liteManage.conflict", "")) {
		t.Fatal("lost edits on conflict")
	}
	click("Refresh")
	wait()
	if s.conflict || s.page != "" {
		t.Fatal("refresh failed")
	}
	click("Close")
	if a.sb.litePanel != nil {
		t.Fatal("did not close")
	}
	width, height = 760, 620
	tt = ui.NewTester(a.View, width, height)
	tt.SetRendering(true)
	frame()
	if err := tt.RightClick("Alma"); err != nil {
		t.Fatal(err)
	}
	frame()
	click(liteManageTitle())
	wait()
	if a.sb.litePanel == nil || !tt.HasText("Preview handoff") {
		t.Fatalf("avatar menu failed %v", tt.Texts())
	}
	click("Settings")
	if a.sb.litePanel.page != "settings" {
		t.Fatal("settings unreachable at narrow width")
	}
	a.sb.pers.lite.id = "other"
	frame()
	if a.sb.litePanel != nil || tt.HasText(liteManageTitle()) {
		t.Fatal("panel survived rebind")
	}
}

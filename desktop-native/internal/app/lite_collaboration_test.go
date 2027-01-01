package app

import (
	"github.com/yetone/alma/desktop-native/internal/api"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// Use the real SettingsView and its HTTP stand-in, not a mock of the menu.
func TestLiteCollaborationSettings(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Run("profile_"+mode, func(t *testing.T) {
			t.Setenv("ALMA_LITE", mode)
			h := newSettingsHarness(t, "chat", 2400)
			h.frames(6)
			h.clickNav(t, "More")
			h.frames(2)
			h.tt.Advance(time.Second) // upstream More is now animated
			h.frames(6)
			want := mode == "0"
			for _, name := range []string{"People", "Team", "Voice", "Channels", "Personal agent", "Bots & rooms", "Memory", "Activity recorder"} {
				if got := h.navHas(name); got != want {
					t.Errorf("navigation %s=%v want %v", name, got, want)
				}
			}
			for _, name := range []string{"Chat", "Agents", "MCP servers", "Remote access", "Browser extension"} {
				if !h.navHas(name) {
					t.Errorf("missing core section: %s", name)
				}
			}
			for _, tab := range []string{"people", "team", "whisper", "channels", "personal", "bots", "memory", "activity"} {
				found := false
				for _, hit := range h.a.settingsSearch(tab) {
					if hit.tab == tab {
						found = true
						break
					}
				}
				if found != want {
					t.Errorf("search section %s=%v want %v", tab, found, want)
				}
			}
			// The dedicated Chrome Relay was explicitly restored; both profiles must
			// expose its settings rather than the old in-app Browser.
			chromeFound := false
			for _, hit := range h.a.settingsSearch("chromeRelay") {
				if hit.tab == "chromeRelay" {
					chromeFound = true
					break
				}
			}
			if !chromeFound {
				t.Error("Chrome extension missing from settings search")
			}
			if dir := os.Getenv("ALMA_LITE_UI_SHOTS"); dir != "" {
				h.tt.SetRendering(true)
				h.tt.Frame()
				f, err := os.Create(filepath.Join(dir, "collaboration-mode-"+mode+".png"))
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, h.tt.Image())
				closeErr := f.Close()
				if err != nil {
					t.Fatal(err)
				}
				if closeErr != nil {
					t.Fatal(closeErr)
				}
			}
			if !want {
				h.a.sb.pers.id = "old-personal"
				h.a.bots.rooms = []api.BotRoom{{ThreadID: "old-room"}}
				if sidebarAlmaCardOn(true, true) || h.a.persThread("old-personal") || h.a.sbBotCardThread("old-room") || h.a.botRoomFor("old-room") != nil {
					t.Fatal("legacy Personal/Bot card appeared")
				}
				h.a.settingsTree = map[string]any{"memory": map[string]any{"enabled": true, "autoRetrieve": true, "autoSummarize": true}, "activityRecorder": map[string]any{"enabled": true}, "whisper": map[string]any{"enabled": true}, "tts": map[string]any{"autoReadReplies": true, "readNotifications": true}}
				for _, key := range []string{"whisper.enabled", "tts.autoReadReplies", "tts.readNotifications", "memory.enabled", "memory.autoRetrieve", "memory.autoSummarize", "activityRecorder.enabled"} {
					if truthy(h.a.settingAt(key)) {
						t.Errorf("old setting activated %s", key)
					}
				}
				h.a.showSettings("whisper", "")
				h.frames(2)
				if h.a.sw.tab != "general" {
					t.Fatalf("old voice settings still opened: %s", h.a.sw.tab)
				}
				h.a.cvTeamOpen("fixture", "", "")
				if h.a.cv.page == "/team" || cvTeamStates[h.a] != nil {
					t.Fatal("team deep link reached its view")
				}
				h.a.showSettings("memory", "")
				h.frames(2)
				if h.a.sw.tab != "general" {
					t.Fatalf("memory settings still opened: %s", h.a.sw.tab)
				}
				h.a.showSettings("activity", "")
				h.frames(2)
				if h.a.sw.tab != "general" {
					t.Fatalf("activity settings still opened: %s", h.a.sw.tab)
				}
				h.a.showSettings("people", "")
				h.frames(2)
				if h.a.sw.tab != "general" {
					t.Errorf("stale settings route: %s", h.a.sw.tab)
				}
			}
		})
	}
}

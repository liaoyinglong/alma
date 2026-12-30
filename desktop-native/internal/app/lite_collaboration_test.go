package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

// Use the real SettingsView and its HTTP stand-in, not a mock of the menu.
func TestLiteCollaborationSettings(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Run("profile_"+mode, func(t *testing.T) {
			t.Setenv("ALMA_LITE", mode)
			h := newSettingsHarness(t, "chat", 1800)
			h.frames(6)
			h.clickNav(t, "More")
			h.frames(6)
			want := mode == "0"
			for _, name := range []string{"People", "Team"} {
				if got := h.navHas(name); got != want {
					t.Errorf("navigation %s=%v want %v", name, got, want)
				}
			}
			for _, name := range []string{"Chat", "Agents", "MCP servers", "Remote access"} {
				if !h.navHas(name) {
					t.Errorf("missing core section: %s", name)
				}
			}
			for _, tab := range []string{"people", "team"} {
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
				h.a.cvTeamOpen("fixture", "", "")
				if h.a.cv.page == "/team" || cvTeamStates[h.a] != nil {
					t.Fatal("team deep link reached its view")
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

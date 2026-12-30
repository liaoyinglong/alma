package app

import (
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestLiteCollaborationHerdrSettings(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("ALMA_LITE", mode)
			h := newSettingsHarness(t, "general", 2400)
			h.frames(15)
			want := mode == "0"
			for _, check := range []struct{ query, anchor string }{{"herdr only", "settings-general-herdr"}, {"recap an agent chat", "settings-general-herdr-recaps"}, {"notify when an agent", "settings-general-herdr-notifications"}} {
				found := false
				for _, hit := range h.a.settingsSearch(check.query) {
					if hit.anchor == check.anchor {
						found = true
						break
					}
				}
				if found != want {
					t.Errorf("search %s=%v want %v", check.query, found, want)
				}
			}
			if h.tt.HasText("Notify when an agent asks or finishes") != want {
				t.Errorf("Herdr notifications row visibility")
			}
			if !h.tt.HasText("Notify when a chat finishes") {
				t.Error("ordinary Chat notification missing")
			}
			if !want {
				if !liteHerdrRouteUnavailable("/agents/local/pane") || liteHerdrRouteUnavailable("/agents/local/screen") || liteHerdrRouteUnavailable(bdRoute) || liteHerdrRouteUnavailable(lgRoute) {
					t.Fatal("Herdr vs screen/board route boundary")
				}
			}
			if dir := os.Getenv("ALMA_LITE_UI_SHOTS"); dir != "" {
				h.tt.SetRendering(true)
				h.tt.Frame()
				f, err := os.Create(filepath.Join(dir, "herdr-mode-"+mode+".png"))
				if err != nil {
					t.Fatal(err)
				}
				e := png.Encode(f, h.tt.Image())
				ce := f.Close()
				if e != nil {
					t.Fatal(e)
				}
				if ce != nil {
					t.Fatal(ce)
				}
			}
		})
	}
}

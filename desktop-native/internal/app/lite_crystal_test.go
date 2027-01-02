package app

import (
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"net/http"
	"sync/atomic"
	"testing"
)

func TestLiteCrystalSettingsAndDiscovery(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("ALMA_LITE", mode)
			var requests atomic.Int32
			h := newSettingsHarnessWith(t, "data", 1400, func(w http.ResponseWriter, r *http.Request) bool {
				if r.URL.Path != "/api/crystal/config" {
					return false
				}
				requests.Add(1)
				_, _ = w.Write([]byte(`{"config":{"passiveEnabled":true},"defaults":{}}`))
				return true
			})
			h.tt.SetRendering(true)
			h.frames(15)
			want := !desktopLiteEnabled()
			if got := h.tt.HasText(i18n.T("crystal.settings.title", "Crystallization")); got != want {
				t.Errorf("Data settings Crystallization=%v want %v", got, want)
			}
			if (requests.Load() > 0) != want {
				t.Errorf("unexpected config fetch count %d", requests.Load())
			}
			if h.a.featOn(featCrystal) != want {
				t.Fatal("wrong sidebar dock visibility")
			}
			rows := visibleCrystalRefs([]string{"crystal", "snippet", "bundle"}, func(s string) string { return s })
			if !want && (len(rows) != 1 || rows[0] != "snippet") || want && len(rows) != 3 {
				t.Fatal("wrong Full server candidates", rows)
			}
			featShot(t, h.tt, "data-crystal-mode-"+mode)
		})
	}
}

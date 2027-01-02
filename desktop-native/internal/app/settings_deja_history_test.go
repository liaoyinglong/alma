//go:build alma_lite && !js

package app

import (
	"encoding/json"
	"image/png"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
)

// Actual MyGo Settings controls, with a synthetic local server/consent and no real chat history.
func TestDejaSettingsNative(t *testing.T) {
	home := t.TempDir()
	for _, k := range []string{"HOME", "APPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(k, home)
	}
	cfg, e := os.UserConfigDir()
	if e != nil {
		t.Fatal(e)
	}
	dir := filepath.Join(cfg, "D-Alma", "deja-history")
	if e = os.MkdirAll(dir, 0700); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(dir, "consent"), []byte("synthetic-only"), 0600); e != nil {
		t.Fatal(e)
	}
	var mu sync.Mutex
	var actions []string
	fixture := api.DejaHistoryStatus{Available: true}
	sh := newSettingsHarnessWith(t, "general", 880, func(w http.ResponseWriter, r *http.Request) bool {
		if r.URL.Path != "/api/lite/deja/history" {
			return false
		}
		if r.Header.Get("X-D-Alma-Local-Consent") != "synthetic-only" {
			http.Error(w, "no consent", 403)
			return true
		}
		mu.Lock()
		defer mu.Unlock()
		if r.Method == "POST" {
			var b struct{ Action string }
			if json.NewDecoder(r.Body).Decode(&b) != nil {
				http.Error(w, "bad", 400)
				return true
			}
			actions = append(actions, b.Action)
			switch b.Action {
			case "backfill":
				fixture.Processed = 4
				fixture.Skipped = 1
				fixture.LastSuccess = time.Now().UTC().Format(time.RFC3339)
			case "enable":
				fixture.Enabled = true
			case "disable":
				fixture.Enabled = false
			}
		}
		json.NewEncoder(w).Encode(fixture)
		return true
	})
	// The section also has a searchable deep link; jump there like keyboard users can.
	sh.a.showSettings("general", dejaAnchor)
	sh.frames(35)
	st := pageState[dejaSettingsState](&sh.a.sw, "deja-history")
	if !st.loaded || st.status.Enabled || !st.status.Available {
		t.Fatalf("initial %+v", st)
	}
	sh.click(t, "Import history")
	sh.frames(20)
	if st.status.Enabled || st.status.Processed != 4 {
		t.Fatalf("backfill changed future opt-in or didn't finish: %+v", st)
	}
	sh.clickSwitch(t, "Sync new turns")
	sh.frames(20)
	if !st.status.Enabled {
		t.Fatal("switch did not enable")
	}
	if out := os.Getenv("ALMA_E2E_SHOTS"); out != "" {
		for _, lang := range []string{"en", "zh"} {
			i18n.SetLanguage(lang)
			sh.tt.SetDark(lang == "zh")
			sh.a.showSettings("general", dejaAnchor)
			sh.frames(20)
			name := filepath.Join(out, "deja-settings-"+lang+".png")
			f, e := os.Create(name)
			if e != nil {
				t.Fatal(e)
			}
			if e = png.Encode(f, sh.tt.Image()); e != nil {
				f.Close()
				t.Fatal(e)
			}
			if e = f.Close(); e != nil {
				t.Fatal(e)
			}
		}
		i18n.SetLanguage("en")
		sh.frames(10)
	}
	sh.clickSwitch(t, "Sync new turns")
	sh.frames(20)
	mu.Lock()
	defer mu.Unlock()
	if !reflect.DeepEqual(actions, []string{"backfill", "enable", "disable"}) {
		t.Fatalf("actions = %v", actions)
	}
	sh.a.client.Remote = true
	if sh.a.dejaSettingsLocal() {
		t.Fatal("displayed on remote connection")
	}
}

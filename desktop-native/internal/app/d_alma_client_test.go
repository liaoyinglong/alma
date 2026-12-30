package app

import (
	"errors"
	"image/png"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/clientidentity"
)

func TestDAlmaClientNative(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	t.Setenv("ALMA_DATA_DIR", t.TempDir())
	t.Setenv("ALMA_NATIVE_PREFS", filepath.Join(t.TempDir(), "prefs.json"))
	clientidentity.Activate(true)
	defer clientidentity.Activate(false)
	a := New()
	defer a.Close()
	if a.daemonRowShown() || aboutUpdatesEnabled() {
		t.Fatal("exclusive owner settings active")
	}
	if a.ux22WindowTitle() != "D-Alma" {
		t.Fatal(a.ux22WindowTitle())
	}
	if filepath.Dir(cmpPrefsPath()) != clientidentity.LocalDir() || filepath.Dir(cvLocalDefaultPath()) != clientidentity.LocalDir() {
		t.Fatalf("client state shares backend directory: composer=%q local=%q expected=%q", cmpPrefsPath(), cvLocalDefaultPath(), clientidentity.LocalDir())
	}
	// No direct SQLite fallback even when no backend is connected.
	store := gd1Store{dbPath: filepath.Join(t.TempDir(), "chat_threads.db")}
	if r, e := store.run("patch", "{}"); r != "" || e != nil {
		t.Fatal(r, e)
	}
	a.SetBackendError(errors.New("No compatible Alma server at http://127.0.0.1:23001."))
	tt := ui.NewTester(a.View, 1050, 740)
	for range 5 {
		tt.Advance(16 * time.Millisecond)
		tt.Frame()
	}
	if !tt.HasText("D-Alma · Waiting for shared server") || !tt.HasText("Retry") {
		t.Fatalf("shared-server recovery UI missing: %v", tt.Texts())
	}
	if dir := os.Getenv("ALMA_LITE_UI_SHOTS"); dir != "" {
		tt.SetRendering(true)
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, "d-alma-shared-server.png"))
		if err != nil {
			t.Fatal(err)
		}
		if err = png.Encode(f, tt.Image()); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}

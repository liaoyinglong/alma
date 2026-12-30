package nupdate

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestLiteManualUpdateDoesNotContactFeed(t *testing.T) {
	dir := t.TempDir()
	var calls atomic.Int32
	feed := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { calls.Add(1); w.WriteHeader(418) }))
	defer feed.Close()
	t.Setenv("ALMA_UPDATE_URL", feed.URL)
	if err := os.WriteFile(filepath.Join(dir, ConfigFile), []byte(ConfigText("", "lite-local")+"updates: manual-only\n"), 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "Alma.app", "Contents", "MacOS"), 0755); err != nil {
		t.Fatal(err)
	}
	c, err := Load(dir, filepath.Join(dir, "Alma.app", "Contents", "MacOS", "Alma"), "1.2.3")
	if err != nil {
		t.Fatal(err)
	}
	if !c.ManualOnly || c.Enabled() {
		t.Fatalf("physical policy lost: %+v", c)
	}
	ctx := context.Background()
	u := &Updater{Config: c, CacheDir: t.TempDir()}
	if _, err := u.Check(ctx); err == nil {
		t.Fatal("explicit Check must be disabled")
	}
	if err := u.Prewarm(ctx); err != nil {
		t.Fatal(err)
	}
	up := &Update{u: u, Version: "9.0.0"}
	if err := up.Install(ctx, nil); err == nil {
		t.Fatal("direct install must be disabled")
	}
	if n := calls.Load(); n != 0 {
		t.Fatalf("%d network requests", n)
	}
}

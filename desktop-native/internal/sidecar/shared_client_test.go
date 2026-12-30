package sidecar

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"testing"

	"github.com/yetone/alma/desktop-native/internal/api"
)

func TestSharedAttachNoOwnership(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("ALMA_DATA_DIR", dir)
	const id = "5b5f035b-b591-4b81-9dcf-3341909da216"
	if err := os.WriteFile(filepath.Join(dir, "device-id"), []byte(id), 0600); err != nil {
		t.Fatal(err)
	}
	uid := os.Getuid()
	var health = HealthInfo{Status: "ok", DeviceID: id, UID: &uid, Daemon: true, Version: "1.2.3", GoVersion: "1.2.3", DataDir: dir}
	var calls int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path == "/api/health" {
			json.NewEncoder(w).Encode(health)
			return
		}
		if r.URL.Path == "/api/threads" {
			json.NewEncoder(w).Encode([]map[string]string{{"id": "same-thread", "title": "same history"}})
			return
		}
		t.Errorf("unexpected method/path %s %s", r.Method, r.URL.Path)
	}))
	defer ts.Close()
	u, _ := url.Parse(ts.URL)
	port, _ := strconv.Atoi(u.Port())
	// Both clients use exactly the same local server and port. No spawn,
	// probe of another port, daemon upgrade, or DB operation.
	for _, mode := range []string{"full", "lite"} {
		t.Run(mode, func(t *testing.T) {
			s, err := AttachShared(context.Background(), port, "1.2.3")
			if err != nil || s.Owned || s.BaseURL != ts.URL {
				t.Fatalf("%+v %v", s, err)
			}
			client := api.NewClient(s.BaseURL)
			threads, err := client.Threads(context.Background(), false)
			if err != nil || len(threads) != 1 || threads[0].ID != "same-thread" {
				t.Fatalf("%+v %v", threads, err)
			}
			s.Stop() // merely detaches, no server process can be killed
		})
	}
	for name, change := range map[string]func(*HealthInfo){
		"wrong version": func(h *HealthInfo) { h.Version = "2.0.0" },
		"mismatch":      func(h *HealthInfo) { h.VersionMismatch = true },
		"wrong data":    func(h *HealthInfo) { h.DeviceID = "another" },
		"no identity":   func(h *HealthInfo) { h.DeviceID = "" },
	} {
		t.Run(name, func(t *testing.T) {
			old := health
			change(&health)
			defer func() { health = old }()
			if _, err := AttachShared(context.Background(), port, "1.2.3"); err == nil {
				t.Fatal("incorrectly attached")
			}
		})
	}
	if calls != 8 {
		t.Fatalf("want exactly 8 requests, got %d", calls)
	}
	if files, _ := os.ReadDir(dir); len(files) != 1 {
		t.Fatalf("client wrote data: %+v", files)
	}
	ts.Close()
	if _, err := AttachShared(context.Background(), port, "1.2.3"); err == nil {
		t.Fatal("missing server must not start another")
	}
}

func TestSharedDataDirRetainsOriginal(t *testing.T) {
	t.Setenv("ALMA_DATA_DIR", "")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("APPDATA", t.TempDir())
	if dir := Gd1DataDir(); dir != defaultDesktopDataDir() || filepath.Base(dir) != "alma" {
		t.Fatalf("unexpected server directory %q", dir)
	}
	override := t.TempDir()
	t.Setenv("ALMA_DATA_DIR", override)
	if Gd1DataDir() != override || defaultDesktopDataDir() == override {
		t.Fatal("client identity changed shared server path")
	}
}

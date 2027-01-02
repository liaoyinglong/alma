package server

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/yetone/alma/server-go/internal/dejahistory"
	"github.com/yetone/alma/server-go/internal/mobilerelay"
	"github.com/yetone/alma/server-go/internal/nodechild"
	"github.com/yetone/alma/server-go/internal/schema"
	"github.com/yetone/alma/server-go/internal/store"
)

func TestDAlmaServerSharedSessions(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("ALMA_LITE", mode)
			dir := t.TempDir()
			path := filepath.Join(dir, store.DBFile)
			if _, err := schema.Migrate(context.Background(), path); err != nil {
				t.Fatal(err)
			}
			s := New(Config{DataDir: dir, Daemon: true, DAlmaShared: mode == "1", BuildVersion: "fixture-version", Child: nodechild.Config{Lazy: true}})
			s.openDB()
			if s.DB() == nil {
				t.Fatal("not ready")
			}
			defer s.DB().Close()
			s.markStartupDone(true)
			srv := httptest.NewServer(s)
			defer srv.Close()
			a, b := &http.Client{Transport: &http.Transport{}}, &http.Client{Transport: &http.Transport{}}
			defer a.CloseIdleConnections()
			defer b.CloseIdleConnections()
			call := func(c *http.Client, method, p, body string, status int, out any) {
				t.Helper()
				r, err := http.NewRequest(method, srv.URL+p, bytes.NewBufferString(body))
				if err != nil {
					t.Fatal(err)
				}
				r.Header.Set("Content-Type", "application/json")
				resp, err := c.Do(r)
				if err != nil {
					t.Fatal(err)
				}
				defer resp.Body.Close()
				if resp.StatusCode != status {
					t.Fatalf("%s %s: %d", method, p, resp.StatusCode)
				}
				if err = json.NewDecoder(resp.Body).Decode(out); err != nil {
					t.Fatal(err)
				}
			}
			var h struct {
				DeviceID, Version, DataDir string
				DAlmaShared                bool
			}
			call(a, "GET", "/api/health", "", 200, &h)
			id, err := os.ReadFile(filepath.Join(dir, "device-id"))
			if err != nil || string(id) != h.DeviceID || h.Version != "fixture-version" || h.DataDir != dir || h.DAlmaShared != (mode == "1") {
				t.Fatalf("unexpected health %+v; %v", h, err)
			}
			probe := httptest.NewRequest("POST", "http://127.0.0.1/api/d-alma/capture-fallback", bytes.NewBufferString("{}"))
			probe.RemoteAddr = "127.0.0.1:12345"
			probe.Header.Set(mobilerelay.PhoneProofHeader, s.Secret)
			recorder := httptest.NewRecorder()
			s.ServeHTTP(recorder, probe)
			wantStatus := 404
			if mode == "1" {
				wantStatus = 403
			}
			if recorder.Code != wantStatus || (mode == "1" && !strings.Contains(recorder.Body.String(), "local native client only")) {
				t.Fatalf("phone request to local-only fallback %d want %d", recorder.Code, wantStatus)
			}
			// Importing local history must never be a paired-phone operation,
			// even if the relay delivers it to a loopback address.
			probe.URL.Path = dejahistory.Path
			recorder = httptest.NewRecorder()
			s.ServeHTTP(recorder, probe)
			if recorder.Code != wantStatus {
				t.Fatalf("phone request to Deja: %d, want %d", recorder.Code, wantStatus)
			}
			if s.ACP == nil || s.MCP == nil || s.Relay == nil {
				t.Fatal("core ACP/MCP/Relay missing")
			}
			var row struct{ ID, Title string }
			call(a, "POST", "/api/threads", `{"title":"D-Alma shared"}`, 201, &row)
			var updated struct{ ID, Title string }
			call(b, "PUT", "/api/threads/"+row.ID, `{"title":"Shared updated"}`, 200, &updated)
			a.CloseIdleConnections()
			var rows []struct{ ID, Title string }
			call(b, "GET", "/api/threads?fields=list", "", 200, &rows)
			if len(rows) != 1 || rows[0].ID != row.ID || rows[0].Title != updated.Title {
				t.Fatal(rows, updated)
			}
			if !s.Child.Idle() {
				t.Fatal("operation unexpectedly woke Node")
			}
		})
	}
}

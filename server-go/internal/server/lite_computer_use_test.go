package server

import (
	"github.com/yetone/alma/server-go/internal/liteprofile"
	"net/http/httptest"
	"testing"
)

func TestLiteComputerUseRoutes(t *testing.T) {
	for _, mode := range []string{"1", "0"} {
		t.Setenv("ALMA_LITE", mode)
		s := New(Config{DataDir: t.TempDir(), Routes: "all"})
		s.early.Store(true)
		for _, path := range []string{"/api/computer-use/ping", "/api/computer-use/action_log", "/api/pip/computer-use-activity"} {
			if liteprofile.ComputerUsePath(path) != (mode == "1") {
				t.Fatal(path, mode)
			}
			if mode == "1" {
				w := httptest.NewRecorder()
				s.ServeHTTP(w, httptest.NewRequest("POST", "http://127.0.0.1"+path, nil))
				if w.Code != 404 {
					t.Fatal(path, w.Code)
				}
			}
		}
		registered := false
		routes, _ := s.Registry.Routes()
		for _, r := range routes {
			if r.Path == "/api/computer-use/status" {
				registered = true
			}
		}
		if registered != (mode == "0") {
			t.Fatal("automation API registration", mode, registered)
		}
		if s.cuDriver == nil || s.Relay == nil || s.ACP == nil {
			t.Fatal("shared remote driver, Relay or ACP missing")
		}
		for _, path := range []string{"/ws/screen", "/api/herdr/open-url", "/api/herdr-remote", "/api/mcp-servers", "/api/threads", "/api/computer-user"} {
			if liteprofile.ComputerUsePath(path) {
				t.Fatal("blocked", path)
			}
		}
	}
}

package server

import (
	"github.com/yetone/alma/server-go/internal/liteprofile"
	"net/http/httptest"
	"testing"
)

func TestLiteCrystalRoutesAndExtractor(t *testing.T) {
	for _, mode := range []string{"1", "0"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("ALMA_LITE", mode)
			s := New(Config{DataDir: t.TempDir(), Routes: "all"})
			lite := liteprofile.Enabled()
			if (s.Crystal == nil) != lite || s.Briefs == nil {
				t.Fatal("wrong runtime registrations")
			}
			if lite {
				for _, p := range []string{"/api/crystal/overview", "/api/crystal/seeds", "/api/crystal/x/confirm", "/__alma_go/crystal-node"} {
					w := httptest.NewRecorder()
					s.ServeHTTP(w, httptest.NewRequest("POST", "http://127.0.0.1"+p, nil))
					if w.Code != 404 {
						t.Errorf("%s: got %d", p, w.Code)
					}
				}
			}
		})
	}
}

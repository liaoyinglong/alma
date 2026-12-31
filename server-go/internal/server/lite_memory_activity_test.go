package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/yetone/alma/server-go/internal/jsonx"
	"github.com/yetone/alma/server-go/internal/liteprofile"
)

func TestLiteMemoryActivity(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Run(mode, func(t *testing.T) {
			t.Setenv("ALMA_LITE", mode)
			s := New(Config{DataDir: t.TempDir(), Routes: "all"})
			s.early.Store(true)
			s.nodeEnv = append(s.nodeEnv, "ALMA_NATIVE_BUNDLE=1")
			old, _ := jsonx.Parse([]byte(`{"activityRecorder":{"enabled":true},"memory":{"enabled":true,"autoRetrieve":true}}`))
			st, _ := jsonx.AsObject(old)
			lite := mode == "1"
			if (s.Activity == nil) != lite {
				t.Fatalf("screen recorder runtime present in mode %s", mode)
			}
			if !s.SmallWS.Owned() || (s.SmallWS.Memory == nil) != lite || s.SmallWS.Skills == nil || s.SmallWS.MCP == nil {
				t.Fatalf("wrong small websocket hubs in mode %s", mode)
			}
			if (s.Registry.LookupWS(httptest.NewRequest(http.MethodGet, "/ws/memory", nil)) == nil) != lite {
				t.Fatal("memory websocket registered in wrong profile")
			}
			if lite {
				// Exercise the real public Server endpoint, not just the
				// path predicate. Old clients are refused before proxying
				// to Node (no Node child is running in this fixture).
				srv := httptest.NewServer(s)
				defer srv.Close()
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				c, resp, err := websocket.Dial(ctx, "ws"+strings.TrimPrefix(srv.URL, "http")+"/ws/memory", nil)
				if c != nil {
					c.CloseNow()
				}
				if err == nil || resp == nil || resp.StatusCode != http.StatusNotFound {
					t.Fatalf("Lite memory websocket upgrade should be refused: %v %v", resp, err)
				}
				s.SmallWS.MemoryEvent("message_added", jsonx.NewObject())
				s.SmallWS.AwaitHandover(ctx)
			}
			if got := nodeServiceReason(st, true, false, false, false, false, false, false, false); (got == "") != lite {
				t.Fatalf("sidecar wake reason %q, mode %s", got, mode)
			}
			ar, _ := jsonx.AsObject(st.Val("activityRecorder"))
			if s.recorderAutoStart(ar) == lite {
				t.Fatal("saved recorder enabled flag not fenced")
			}
			for _, path := range []string{"/api/memories", "/api/memories/sleep/run", "/api/activity-recorder/config", "/api/tool-model/memory", "/ws/memory", "/__alma_go/activity-node"} {
				if liteprofile.MemoryActivityPath(path) != lite {
					t.Fatalf("unexpected profile: %s", path)
				}
				if lite {
					w := httptest.NewRecorder()
					s.ServeHTTP(w, httptest.NewRequest(http.MethodPost, "http://127.0.0.1"+path, strings.NewReader("{}")))
					if w.Code != http.StatusNotFound {
						t.Errorf("%s: %d", path, w.Code)
					}
				}
			}
			for _, path := range []string{"/api/threads", "/api/mcp-servers", "/api/mobile-relay/status", "/api/tool-model", "/api/herdr/file", "/ws/screen", "/api/references/search"} {
				if liteprofile.MemoryActivityPath(path) {
					t.Errorf("core path disabled: %s", path)
				}
			}
			routes, _ := s.Registry.Routes()
			for _, path := range []string{"/api/memories", "/api/activity-recorder/config"} {
				found := false
				for _, r := range routes {
					if r.Path == path && r.Method == "GET" {
						found = true
						break
					}
				}
				if found == lite {
					t.Errorf("route %s registration=%v, mode=%s", path, found, mode)
				}
			}
			if s.Relay == nil || s.RelayOAuth == nil || s.ACP == nil {
				t.Fatal("core relay/ACP service missing")
			}
		})
	}
}

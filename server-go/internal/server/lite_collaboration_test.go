package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/yetone/alma/server-go/internal/jsonx"
)

// Exercise the public entry point: a disabled Go route normally falls through
// to Node, so merely not registering Team's handlers is not enough.
func TestLiteCollaborationHTTP(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	s := New(Config{DataDir: t.TempDir(), Routes: "all"})
	s.early.Store(true)
	if s.TeamHost != nil || s.TeamWS != nil || s.Relay == nil || s.RelayOAuth == nil {
		t.Fatal("Team runtime must be absent; phone Relay and its OAuth must remain")
	}
	for _, tc := range []struct{ method, path string }{
		{"GET", "/api/TEAM/status/"}, {"POST", "/api/team/host/enable"},
		{"GET", "/api/people"}, {"DELETE", "/api/people/Ada"}, {"GET", "/ws/team?test=1"},
	} {
		w := httptest.NewRecorder()
		req := httptest.NewRequest(tc.method, "http://127.0.0.1"+tc.path, nil)
		s.ServeHTTP(w, req)
		if w.Code != http.StatusNotFound {
			t.Errorf("%s %s: %d", tc.method, tc.path, w.Code)
		}
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1/api/health", nil))
	if w.Code != 200 {
		t.Fatalf("ordinary health endpoint: %d", w.Code)
	}
}

func TestLiteCollaborationBoot(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	host := jsonx.NewObject()
	host.Set("enabled", true)
	team := jsonx.NewObject()
	team.Set("host", host)
	st := jsonx.NewObject()
	st.Set("team", team)
	reason := func() string { return nodeServiceReason(st, false, false, false, false, false, false, false, false) }
	if got := reason(); got != "" {
		t.Errorf("old host setting demanded %q", got)
	}
	// A nil DB is intentional: no lookup at all for saved memberships.
	if got := new(Server).teamMemberBootNeed(context.Background(), nil, st); got != "" {
		t.Errorf("member: %q", got)
	}
	t.Setenv("ALMA_LITE", "0")
	if got := reason(); got != "team host" {
		t.Errorf("full mode: %q", got)
	}
	t.Setenv("ALMA_LITE", "1")
	mobile := jsonx.NewObject()
	mobile.Set("enabled", true)
	mobile.Set("serverUrl", "https://example.invalid")
	mobile.Set("connectCode", "fixture")
	st.Set("mobileRelay", mobile)
	if got := reason(); got != "mobileRelay" {
		t.Errorf("independent mobile relay: %q", got)
	}
}

func TestLiteCollaborationRegistration(t *testing.T) {
	for _, mode := range []string{"0", "1"} {
		t.Setenv("ALMA_LITE", mode)
		s := New(Config{DataDir: t.TempDir(), Routes: "all"})
		if (s.TeamHost != nil) != (mode == "0") || (s.TeamWS != nil) != (mode == "0") {
			t.Fatalf("Team runtime in mode %s", mode)
		}
		routes, _ := s.Registry.Routes()
		for _, target := range []string{"/api/people", "/api/team/status"} {
			found := false
			for _, r := range routes {
				if r.Method == "GET" && r.Path == target {
					found = true
					break
				}
			}
			if found != (mode == "0") {
				t.Errorf("%s: registered in mode %s = %v", target, mode, found)
			}
		}
	}
}

// No channel clients or external connections: only evaluate saved local settings.
func TestLiteCollaborationDormantChannelSettings(t *testing.T) {
	for _, channel := range []string{"telegram", "discord", "feishu", "lark", "weixin", "raft"} {
		t.Run(channel, func(t *testing.T) {
			st := jsonx.NewObject()
			old := jsonx.NewObject()
			old.Set("enabled", true)
			old.Set("botToken", "fixture")
			old.Set("credential", "fixture")
			st.Set(channel, old)
			reason := func() string { return nodeServiceReason(st, false, false, false, false, false, false, false, false) }
			t.Setenv("ALMA_LITE", "0")
			if got := reason(); got != channel {
				t.Errorf("full request: %q", got)
			}
			t.Setenv("ALMA_LITE", "1")
			if got := reason(); got != "" {
				t.Errorf("dormant channel demanded Node: %q", got)
			}
		})
	}
}

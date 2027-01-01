package server

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/yetone/alma/server-go/internal/jsonx"
	"github.com/yetone/alma/server-go/internal/liteprofile"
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

func TestLiteCollaborationVoiceHTTP(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	s := New(Config{DataDir: t.TempDir(), Routes: "all"})
	s.early.Store(true)
	for _, path := range []string{"/api/tts/speech/prewarm", "/api/whisper/models", "/api/speech/transcribe", "/api/dictation/polish", "/api/voice-notes", "/api/voice/send", "/api/threads/example/send-voice", "/api/chat/example/send-voice"} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("POST", "http://127.0.0.1"+path, nil))
		if w.Code != 404 {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
	for _, mode := range []string{"0", "1"} {
		t.Setenv("ALMA_LITE", mode)
		for _, path := range []string{"/api/mcp-servers", "/api/mcp-client/status", "/api/mobile-relay/status", "/api/attachments/my-audio.wav", "/api/threads/id/send-document"} {
			if liteprofile.VoicePath(path) {
				t.Errorf("retained path %s blocked", path)
			}
		}
		if liteprofile.VoicePath("/api/tts/generate") != (mode == "1") {
			t.Errorf("voice gate mode %s", mode)
		}
	}
}

func TestLiteCollaborationChannelHTTP(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	s := New(Config{DataDir: t.TempDir(), Routes: "all"})
	if s.TelegramBrain != nil || s.DiscordBrain != nil || s.FeishuBrain != nil || s.WeixinBrain != nil || s.Raft != nil || s.PluginChats != nil {
		t.Fatal("channel brains must not register in Lite")
	}
	s.early.Store(true)
	for _, path := range []string{"/api/channels/telegram", "/api/discord/servers", "/api/feishu/connect/start", "/api/weixin/qrcode", "/api/dingtalk/restart", "/api/raft/status", "/api/settings/test-telegram", "/api/settings/detect-telegram-users", "/api/settings/test-dingtalk", "/api/plugin-channels", "/api/chat/id/send-text", "/api/chat/id/send-photo", "/api/bots/id/channels", "/__alma_go/pluginchannel-brain"} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("POST", "http://127.0.0.1"+path, nil))
		if w.Code != 404 {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
	for _, path := range []string{"/api/chat/completions", "/api/threads/id/send-document", "/api/mobile-relay/status", "/api/mcp-servers", "/api/settings", "/ws/threads", "/ws/plugins"} {
		if liteprofile.ChannelPath(path) {
			t.Errorf("retained %s blocked", path)
		}
	}
}

func TestLiteCollaborationPersonalHTTP(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	s := New(Config{DataDir: t.TempDir(), Routes: "all"})
	if s.Bots != nil || s.personalGoBoot() || s.personalBootNeed(context.Background(), nil) != "" || s.personalIdle() != nil {
		t.Fatal("Personal/bot runtime woke in Lite")
	}
	s.early.Store(true)
	for _, path := range []string{"/api/personal", "/api/personal/dispatch", "/api/bots", "/api/bots/id", "/api/rooms", "/api/groups/bots", "/api/groups/targets"} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("POST", "http://127.0.0.1"+path, nil))
		if w.Code != 404 {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
	for _, path := range []string{"/api/threads", "/api/threads/old-bot-thread", "/api/cron/jobs", "/api/webhooks", "/api/mcp-servers", "/api/mobile-relay/status", "/api/people-search"} {
		if liteprofile.PersonalPath(path) {
			t.Errorf("core %s blocked", path)
		}
	}
}

func TestLiteCollaborationHerdrHTTP(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	t.Setenv("ALMA_GO_HERDR", "1")
	s := New(Config{DataDir: t.TempDir(), Routes: "all"})
	if s.herdrRT != nil {
		t.Fatal("Herdr runtime installed in Lite")
	}
	// The upstream Board/Legion auto-verification code must remain dormant
	// alongside the removed Herdr execution runtime. Core inventory and
	// the independent Remote Desktop/Relay transport do not need them.
	if s.swarms != nil || s.leads != nil || s.legion != nil || s.boards != nil {
		t.Fatal("Herdr orchestration runtime installed in Lite")
	}
	// Settings changes and the lazy boot no longer access user agent folders.
	if (*Server)(nil).herdrSkillsNeed(context.Background(), nil) != "" {
		t.Fatal("skills wake before profile check")
	}
	(*Server)(nil).installHerdrSkills(context.Background(), nil)
	(*Server)(nil).herdrSkillsWritten(nil, nil)
	s.early.Store(true)
	for _, path := range []string{"/api/herdr/launch", "/api/herdr/setup/install", "/api/herdr/rpc", "/api/herdr/agents", "/api/herdr/workspaces", "/ws/herdr", "/ws/herdr/chat"} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest("POST", "http://127.0.0.1"+path, nil))
		if w.Code != 404 {
			t.Errorf("%s: %d", path, w.Code)
		}
	}
	// The new Full-only account failover routes must not invoke any agent,
	// inspect login hints, or dispatch a coding task when in Lite.
	for _, tc := range []struct{ method, path string }{
		{"GET", "/api/herdr/far-state"},
		{"GET", "/api/herdr/failover-candidates?pane=fixture"},
		{"POST", "/api/herdr/handoff"},
	} {
		w := httptest.NewRecorder()
		s.ServeHTTP(w, httptest.NewRequest(tc.method, "http://127.0.0.1"+tc.path, nil))
		if w.Code != 404 {
			t.Errorf("%s %s: %d", tc.method, tc.path, w.Code)
		}
	}
	w := httptest.NewRecorder()
	s.ServeHTTP(w, httptest.NewRequest("GET", "http://127.0.0.1/api/herdr/info", nil))
	if w.Code != 200 || !strings.Contains(w.Body.String(), `"online":false`) {
		t.Fatal("legacy computer discovery response", w.Code, w.Body)
	}
	for _, path := range []string{"/api/herdr-remote/token/id/api/health", "/api/herdr-remote/token/id/ws/screen", "/api/alma-remote/token/id/api/threads", "/api/herdr/computers", "/api/herdr/open-url", "/api/herdr/file", "/api/herdr/image/old.png", "/api/health", "/ws/screen", "/ws/chrome", "/api/mobile-relay/status", "/api/mcp-servers"} {
		if liteprofile.HerdrPath(path) {
			t.Errorf("shared path blocked %s", path)
		}
	}
}

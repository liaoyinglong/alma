package server

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/yetone/alma/server-go/internal/nodechild"
	"github.com/yetone/alma/server-go/internal/schema"
	"github.com/yetone/alma/server-go/internal/store"
)

// Exercise the actual Go routes and auth/origin/bridge dispatch, not a
// duplicate server. All tokens and extension files are temporary; no real
// user-browser profile, provider, account or external Relay is involved.
func chromeRelayLocalServer(t *testing.T) (*Server, *httptest.Server, string) {
	t.Helper()
	t.Setenv("ALMA_LITE", "1")
	t.Setenv("HOME", t.TempDir())
	t.Setenv("USERPROFILE", os.Getenv("HOME"))
	t.Setenv("ALMA_NODE_GEN_LAZY_CHROME", "")
	t.Setenv("ALMA_NODE_GEN_LAZY_CHROMESTATE", "")
	repo, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if _, err := schema.Migrate(t.Context(), filepath.Join(dir, store.DBFile)); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(dir, "server.mjs")
	if err := os.WriteFile(child, []byte("throw new Error('Chrome fixture must stay on Go')"), 0600); err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewUnstartedServer(nil)
	port := ts.Listener.Addr().(*net.TCPAddr).Port
	env := []string{"ALMA_APP_PATH=" + repo}
	if resources := os.Getenv("ALMA_TEST_CHROME_PACKAGED_RESOURCES"); resources != "" {
		if _, err := os.Stat(filepath.Join(resources, "chrome-extension", "manifest.json")); err != nil {
			t.Fatal("packed extension missing", err)
		}
		env = append(env, "ALMA_RESOURCES_PATH="+resources)
	}
	s := New(Config{DataDir: dir, PublicPort: port, Routes: "all", Daemon: true, Child: nodechild.Config{Lazy: true, Script: child, Env: env}})
	s.openDB()
	if s.DB() == nil || s.Chrome == nil || s.ChromeLive == nil {
		t.Fatal("Lite Chrome routes not initialized")
	}
	s.markStartupDone(true)
	ts.Config.Handler = s
	ts.Start()
	t.Cleanup(func() { s.Chrome.Close(); ts.Close(); s.DB().Close() })
	return s, ts, repo
}

func chromeFixtureRequest(t *testing.T, base, method, route, origin, body string, want int, out any) {
	t.Helper()
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, method, base+route, strings.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Alma-Thread-Id", "fixture-thread")
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != want {
		t.Fatalf("%s %s returned %d; want %d", method, route, resp.StatusCode, want)
	}
	if out != nil && json.NewDecoder(resp.Body).Decode(out) != nil {
		t.Fatalf("invalid JSON: %s", route)
	}
}

func TestLiteChromeRelayOfflineHTTP(t *testing.T) {
	s, ts, repo := chromeRelayLocalServer(t)
	const extensionOrigin = "chrome-extension://abcdefghijklmnopabcdefghijklmnop"
	chromeFixtureRequest(t, ts.URL, "GET", "/api/browser-relay/config", "https://fixture.invalid", "", 403, nil)
	chromeFixtureRequest(t, ts.URL, "GET", "/api/chrome-relay/token", extensionOrigin, "", 403, nil)
	chromeFixtureRequest(t, ts.URL, "POST", "/api/chrome-relay/call", "https://fixture.invalid", `{"tool":"tabs"}`, 403, nil)
	chromeFixtureRequest(t, ts.URL, "POST", "/__alma_go/chrome-relay-node", "", `{"op":"state"}`, 404, nil)
	chromeFixtureRequest(t, ts.URL, "POST", "/api/iab/eval", "", `{}`, 404, nil)
	chromeFixtureRequest(t, ts.URL, "GET", "/api/computer-use/status", "", `{}`, 404, nil)
	var cfg struct {
		Token string
		Port  int
	}
	chromeFixtureRequest(t, ts.URL, "GET", "/api/browser-relay/config?instance=fixture", extensionOrigin, "", 200, &cfg)
	if len(cfg.Token) != 64 || cfg.Port != ts.Listener.Addr().(*net.TCPAddr).Port {
		t.Fatal("bootstrap did not issue correctly scoped token")
	}
	ws := "ws" + strings.TrimPrefix(ts.URL, "http") + "/ws/browser-relay?instance=fixture&token="
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	if c, r, err := websocket.Dial(ctx, ws+url.QueryEscape(cfg.Token), &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {"https://fixture.invalid"}}}); err == nil || r == nil || r.StatusCode != 403 {
		if c != nil {
			c.CloseNow()
		}
		t.Fatal("foreign page could reach the relay socket")
	}
	opts := &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {extensionOrigin}}}
	bad, _, err := websocket.Dial(ctx, ws+"invalid", opts)
	if err != nil {
		t.Fatal(err)
	}
	_, _, err = bad.Read(ctx)
	bad.CloseNow()
	if websocket.CloseStatus(err) != 4001 || s.Chrome.Connected() {
		t.Fatal("invalid token was not rejected")
	}
	peer, _, err := websocket.Dial(ctx, ws+url.QueryEscape(cfg.Token), opts)
	if err != nil {
		t.Fatal(err)
	}
	defer peer.CloseNow()
	if err := peer.Write(ctx, websocket.MessageText, []byte(`{"type":"hello","version":"2.1.0","agent":"fixture"}`)); err != nil {
		t.Fatal(err)
	}
	// The hello for an explicit instance now sends the instance's profile.
	// A freshly paired synthetic instance has no grants or competing profiles.
	// Require the correct profile frame before the ping/pong barrier; don't
	// silently consume unexpected frames.
	kind, profile, err := peer.Read(ctx)
	if err != nil || kind != websocket.MessageText {
		t.Fatal("missing profile after extension hello", err)
	}
	var welcome struct {
		Type    string `json:"type"`
		Profile struct {
			ID, Name, Version, State      string
			Allowed, IsDefault, Connected bool
		} `json:"profile"`
	}
	if err := json.Unmarshal(profile, &welcome); err != nil {
		t.Fatal("invalid profile frame after extension hello", err)
	}
	p := welcome.Profile
	if welcome.Type != "profile" || p.ID != "fixture" || p.Name != "Profile 1" || p.Version != "2.1.0" || p.State != "online" || !p.Allowed || !p.IsDefault || !p.Connected {
		t.Fatal("unexpected profile for the synthetic extension instance")
	}
	// Keep the ping/pong barrier before checking session-tagged commands.
	if err := peer.Write(ctx, websocket.MessageText, []byte(`{"type":"ping"}`)); err != nil {
		t.Fatal(err)
	}
	if kind, b, err := peer.Read(ctx); err != nil || kind != websocket.MessageText || string(b) != `{"type":"pong"}` {
		t.Fatal("extension hello did not settle", err)
	}

	until := time.Now().Add(5 * time.Second)
	for !s.Chrome.Connected() && time.Now().Before(until) {
		time.Sleep(10 * time.Millisecond)
	}
	if !s.Chrome.Connected() {
		t.Fatal("valid token could not connect")
	}
	// Respond to actual hub request from the HTTP/CLI route in the fixture.
	response := make(chan error, 1)
	go func() {
		req, err := http.NewRequestWithContext(ctx, "POST", ts.URL+"/api/chrome-relay/tabs", strings.NewReader("{}"))
		if err != nil {
			response <- err
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Alma-Thread-Id", "fixture-thread")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			response <- err
			return
		}
		defer resp.Body.Close()
		var got struct{ Tabs []struct{ Title string } }
		if resp.StatusCode != 200 {
			response <- &fixtureChromeError{}
			return
		}
		if err = json.NewDecoder(resp.Body).Decode(&got); err != nil {
			response <- err
			return
		}
		if len(got.Tabs) != 1 || got.Tabs[0].Title != "Synthetic tab" {
			response <- &fixtureChromeError{}
			return
		}
		response <- nil
	}()
	for {
		_, msg, err := peer.Read(ctx)
		if err != nil {
			t.Fatal(err)
		}
		var r struct {
			ID, Method string
			Params     map[string]any
		}
		if err = json.Unmarshal(msg, &r); err != nil {
			t.Fatal(err)
		}
		if r.Method == "tabs.list" {
			if r.Params["session"] != "fixture-thread" {
				t.Fatal("lost session isolation")
			}
			payload, _ := json.Marshal(map[string]any{"id": r.ID, "result": []map[string]any{{"id": 42, "title": "Synthetic tab", "url": "http://127.0.0.1/fixture", "active": true}}})
			if err := peer.Write(ctx, websocket.MessageText, payload); err != nil {
				t.Fatal(err)
			}
			break
		}
	}
	if err := <-response; err != nil {
		t.Fatal(err)
	}
	// The exact ACP CLI entry point talks to the real restored HTTP handler
	// and propagates its own thread session to the paired extension.
	if node, err := exec.LookPath("node"); err == nil {
		cmd := exec.CommandContext(ctx, node, filepath.Join(repo, "bin", "alma"), "browser", "tabs")
		cmd.Env = append(os.Environ(), "ALMA_API_URL="+ts.URL, "ALMA_THREAD_ID=fixture-thread", "ALMA_TURN_FILE=")
		done := make(chan error, 1)
		go func() {
			out, err := cmd.CombinedOutput()
			if err == nil && !strings.Contains(string(out), "Chrome fixture CLI result") {
				err = &fixtureChromeError{}
			}
			done <- err
		}()
		for {
			_, data, err := peer.Read(ctx)
			if err != nil {
				t.Fatal(err)
			}
			var r struct {
				ID, Method string
				Params     map[string]any
			}
			if err = json.Unmarshal(data, &r); err != nil {
				t.Fatal(err)
			}
			if r.Method != "agent.call" {
				continue
			}
			if r.Params["session"] != "fixture-thread" || r.Params["tool"] != "tabs" {
				t.Fatal("CLI call lost agent session or method")
			}
			reply, _ := json.Marshal(map[string]any{"id": r.ID, "result": map[string]any{"content": []map[string]string{{"type": "text", "text": "Chrome fixture CLI result"}}}})
			if err := peer.Write(ctx, websocket.MessageText, reply); err != nil {
				t.Fatal(err)
			}
			break
		}
		if err := <-done; err != nil {
			t.Fatal("actual alma browser CLI failed", err)
		}
	} else {
		t.Log("Node not on PATH; actual CLI subcase skipped")
	}
	if !s.Child.Idle() {
		t.Fatal("Chrome route unexpectedly woke Node")
	}
}

type fixtureChromeError struct{}

func (*fixtureChromeError) Error() string { return "unexpected synthetic tabs response" }

// Optional actual MV3 integration; the regular job exercises the same Go hub
// and auth using a synthetic extension peer. Run on a machine with Playwright:
// ALMA_TEST_CHROME_EXTENSION=1 go test ./internal/server -run TestLiteChromeExtensionReal -count=1
func TestLiteChromeExtensionReal(t *testing.T) {
	if os.Getenv("ALMA_TEST_CHROME_EXTENSION") != "1" {
		t.Skip("requires an isolated Playwright Chromium")
	}
	s, ts, repo := chromeRelayLocalServer(t)
	var ext struct {
		Path      string
		Available bool
	}
	chromeFixtureRequest(t, ts.URL, "GET", "/api/chrome-relay/extension-path", "", "", 200, &ext)
	// Never load a browser outside this test's temporary app data.
	rel, err := filepath.Rel(s.cfg.DataDir, ext.Path)
	if err != nil || !ext.Available || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		t.Fatal("extension fixture is not in temporary data")
	}
	cmd := exec.CommandContext(t.Context(), "node", filepath.Join(repo, "scripts", "lite-chrome-relay-e2e.mjs"), ts.URL, ext.Path)
	cmd.Dir = repo
	bytes, err := cmd.CombinedOutput()
	t.Logf("%s", bytes)
	if err != nil {
		t.Fatal(err)
	}
	if !s.Child.Idle() {
		t.Fatal("real Chrome fixture unexpectedly woke Node")
	}
}

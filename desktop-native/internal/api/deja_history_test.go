package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func dejaConsentFixture(t *testing.T) {
	t.Helper()
	dir := t.TempDir()
	for _, k := range []string{"HOME", "APPDATA", "XDG_CONFIG_HOME"} {
		t.Setenv(k, dir)
	}
	root, e := os.UserConfigDir()
	if e != nil {
		t.Fatal(e)
	}
	path := filepath.Join(root, "D-Alma", "deja-history")
	if e = os.MkdirAll(path, 0700); e != nil {
		t.Fatal(e)
	}
	if e = os.WriteFile(filepath.Join(path, "consent"), []byte("fixture-only\n"), 0600); e != nil {
		t.Fatal(e)
	}
}
func TestDejaStrictLocalClient(t *testing.T) {
	for _, base := range []string{"https://example.org:123", "http://localhost:23", "http://user@127.0.0.1:12", "http://127.0.0.1:12/path", "http://127.0.0.1:12?anything=1", "http://localhost.localdomain:23", "http://[fe80::1]:23", "http://127.0.0.1", "http://127.0.0.1:12/%2e"} {
		if NewClient(base).CanManageDejaHistory() {
			t.Errorf("unexpected local consent for %s", base)
		}
	}
	c := NewClient("http://[::1]:23001")
	if !c.CanManageDejaHistory() {
		t.Fatal("IPv6 loopback not supported")
	}
	c.Remote = true
	if c.CanManageDejaHistory() {
		t.Fatal("remote tunnel accepted")
	}
}
func TestDejaClientDoesNotFollowRedirects(t *testing.T) {
	dejaConsentFixture(t)
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { t.Error("followed redirect") }))
	defer other.Close()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { http.Redirect(w, r, other.URL, 307) }))
	defer s.Close()
	if _, e := NewClient(s.URL).DejaHistory(context.Background(), "enable"); e == nil {
		t.Fatal("redirect accepted")
	}
}
func TestDejaStatusAndActions(t *testing.T) {
	dejaConsentFixture(t)
	calls := 0
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if r.URL.Path != "/api/lite/deja/history" || r.Header.Get("X-D-Alma-Local-Consent") != "fixture-only" {
			t.Errorf("unexpected endpoint or consent")
		}
		if calls == 1 && r.Method != "GET" {
			t.Error("status mutated settings")
		}
		if calls == 2 {
			var payload struct{ Action string }
			if r.Method != "POST" || json.NewDecoder(r.Body).Decode(&payload) != nil || payload.Action != "backfill" {
				t.Error("unexpected action")
			}
		}
		w.Write([]byte(`{"enabled":false,"available":true,"processed":2,"skipped":1}`))
	}))
	defer s.Close()
	c := NewClient(s.URL)
	for _, action := range []string{"", "backfill"} {
		st, e := c.DejaHistory(context.Background(), action)
		if e != nil || !st.Available || st.Enabled || st.Processed != 2 || st.Skipped != 1 {
			t.Fatalf("%+v %v", st, e)
		}
	}
	if _, e := c.DejaHistory(context.Background(), "arbitrary"); e == nil || calls != 2 {
		t.Fatal("unexpected extra request")
	}
}

func TestDejaOldServerAndActionErrors(t *testing.T) {
	dejaConsentFixture(t)
	for _, tt := range []struct {
		code   int
		body   string
		action string
		want   string
	}{
		{200, "{}", "", ""}, {404, "not found", "", ""}, {403, `{"error":"local_desktop_only"}`, "enable", ""},
		{503, `{"error":"history_unavailable"}`, "backfill", "history_unavailable"},
		{409, `{"error":"busy"}`, "enable", "busy"}, {500, `{"error":"must never repeat arbitrary server text"}`, "retry", ""},
	} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tt.code); w.Write([]byte(tt.body)) }))
		_, e := NewClient(s.URL).DejaHistory(context.Background(), tt.action)
		s.Close()
		if tt.want == "" {
			if e != ErrDejaUnavailable {
				t.Errorf("unexpected error: %v", e)
			}
		} else if e != DejaActionError(tt.want) {
			t.Errorf("got %v, want %s", e, tt.want)
		}
	}
}

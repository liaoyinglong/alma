package app

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
)

// Use the actual conversation composer, not an isolated poAction. Unlike
// creating a thread, a running turn does not own the next draft.
func TestPromptOptimizeWhileStreamingNative(t *testing.T) {
	t.Setenv("ALMA_NATIVE_PREFS", filepath.Join(t.TempDir(), "prefs.json"))
	t.Setenv("ALMA_LITE", "1")
	requests := make(chan api.PromptOptimizeRequest, 4)
	reply := make(chan string, 4)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodPost || r.URL.Path != "/api/prompt/optimize" {
			http.NotFound(w, r)
			return
		}
		var req api.PromptOptimizeRequest
		_ = json.NewDecoder(r.Body).Decode(&req)
		requests <- req
		select {
		case result := <-reply:
			_ = json.NewEncoder(w).Encode(api.PromptOptimizeResponse{Prompt: result, Model: "api:tool"})
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()
	a, _ := liveApp()
	a.defaultModel = "agent:helium"
	a.client = api.NewClient(srv.URL)
	a.generating["t1"] = true
	a.draft["t1"] = "检查这段代码"
	posts := make(chan func(), 128)
	a.post = func(fn func()) { posts <- fn }
	tt := ui.NewTester(a.View, 1000, 720)
	frame := func() {
		for draining := true; draining; {
			select {
			case fn := <-posts:
				fn()
			default:
				draining = false
			}
		}
		tt.Frame()
		tt.Advance(20 * time.Millisecond)
	}
	until := func(why string, ok func() bool) {
		t.Helper()
		for end := time.Now().Add(3 * time.Second); ; {
			frame()
			if ok() {
				return
			}
			if time.Now().After(end) {
				t.Fatalf("%s: draft=%q loading=%v texts=%v", why, a.draft["t1"], a.poEntry("chat:t1").loading, tt.Texts())
			}
			time.Sleep(2 * time.Millisecond)
		}
	}
	for range 3 {
		frame()
	}
	click := func(label string) {
		t.Helper()
		if err := tt.Click(label); err != nil {
			t.Fatalf("%s: %v", label, err)
		}
		frame()
	}
	click("Optimize prompt")
	if !a.poEntry("chat:t1").loading {
		t.Fatal("streaming made optimize unclickable")
	}
	select {
	case req := <-requests:
		if req.Prompt != "检查这段代码" || req.Model != "agent:helium" || req.ThreadID != "t1" {
			t.Fatal(req)
		}
	case <-time.After(time.Second):
		t.Fatal("no optimize POST")
	}
	reply <- "请检查这段代码，并列出关键问题。"
	until("optimized draft", func() bool { return a.draft["t1"] == "请检查这段代码，并列出关键问题。" })
	if !a.generating["t1"] || len(a.cmp.queue["t1"]) != 0 {
		t.Fatal("rewrite interrupted or sent a turn")
	}
	click("Undo optimization")
	if a.draft["t1"] != "检查这段代码" {
		t.Fatal("undo during streaming failed")
	}
	click("Optimize prompt")
	select {
	case <-requests:
	case <-time.After(time.Second):
		t.Fatal("no second request")
	}
	a.draft["t1"] = "我正在继续输入"
	reply <- "stale rewrite"
	until("old request completed", func() bool { return !a.poEntry("chat:t1").loading })
	if a.draft["t1"] != "我正在继续输入" {
		t.Fatal("rewrite clobbered manually edited next draft")
	}
	click("Optimize prompt")
	select {
	case <-requests:
	case <-time.After(time.Second):
		t.Fatal("no third request")
	}
	click("Optimize prompt")
	if a.poEntry("chat:t1").loading || !a.generating["t1"] {
		t.Fatal("cancel affected active turn")
	}
	// Not connected: a typed draft still gives an actionable error on click.
	a.client = nil
	frame()
	click("Optimize prompt")
	if len(a.toasts) == 0 || a.poEntry("chat:t1").loading {
		t.Fatal("no connection feedback")
	}
}

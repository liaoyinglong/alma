package app

import (
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
)

func TestVSCodeEmbeddedDraft(t *testing.T) {
	t.Setenv("ALMA_NATIVE_PREFS", filepath.Join(t.TempDir(), "prefs.json"))
	a := New()
	a.threadsReady = true
	a.settingsTree = map[string]any{}
	oldAuto := cvOnboardingAuto
	cvOnboardingAuto = func() bool { return true }
	defer func() { cvOnboardingAuto = oldAuto }()
	a.current = "test-thread"
	a.defaultModel = "test:model"
	a.threads = []api.Thread{{ID: a.current, Title: "Review checkout", Model: "test:model"}}
	a.state(a.current)
	defer func() { vscodeEmbedded = false; vscodeHostEvent = nil }()
	var got string
	a.EnableVSCodeEmbed(func(kind, thread, value string) { got = kind + " " + thread + " " + value })
	a.draft[a.current] = "Existing unsent text"
	take := func(thread, value string) bool {
		var result bool
		a.VSCodeCommand("draft", thread, value, func(ok bool) { result = ok })
		return result
	}
	if take("other", "wrong chat") {
		t.Fatal("incorrect target accepted")
	}
	if !a.vscodeOpen("file", "src/App.tsx:42") || got != "file test-thread src/App.tsx:42" {
		t.Fatal(got)
	}
	if !a.vscodeToolDiff(&artDiffChange{Type: "edit", FilePath: "src/App.tsx", OldString: "before", NewString: "after"}) || !strings.Contains(got, `"before":"before","after":"after","excerpt":true`) {
		t.Fatal(got)
	}
	if a.draft[a.current] != "Existing unsent text" {
		t.Fatal("draft was changed")
	}
	for i, msg := range []string{"Please inspect src/App.tsx.", "The change is in [src/App.tsx:42](src/App.tsx:42).\n\nUse the existing type."} {
		role := "user"
		if i == 1 {
			role = "assistant"
		}
		raw, _ := json.Marshal(map[string]any{"id": string(rune('a' + i)), "threadId": a.current, "metadata": map[string]any{"depth": i}, "message": map[string]any{"role": role, "parts": []map[string]any{{"type": "text", "text": msg}}}})
		a.handleEvent(api.Event{Type: "message_added", Data: raw})
	}
	tt := ui.NewTester(a.View, 440, 780)
	for range 8 {
		tt.Advance(30 * time.Millisecond)
		tt.Frame()
	}
	save := func(name string) {
		if d := os.Getenv("ALMA_VSCODE_SHOTS"); d != "" {
			tt.SetRendering(true)
			defer tt.SetRendering(false)
			tt.Frame()
			f, e := os.Create(filepath.Join(d, name+".png"))
			if e != nil {
				t.Fatal(e)
			}
			defer f.Close()
			if e = png.Encode(f, tt.Image()); e != nil {
				t.Fatal(e)
			}
		}
	}
	if a.cvApp().onb.visible || tt.HasText("Ready to Experience?") {
		t.Fatal("desktop onboarding covered embedded chat")
	}
	save("draft-before")
	if !take(a.current, "Please review src/App.tsx:42\nUse the canonical type.") {
		t.Fatal("insertion rejected")
	}
	for range 6 {
		tt.Advance(30 * time.Millisecond)
		tt.Frame()
	}
	if !strings.Contains(a.draft[a.current], "Existing unsent text\n\nPlease review src/App.tsx:42") {
		t.Fatal(a.draft[a.current])
	}
	if strings.Contains(a.draft[a.current], "wrong chat") {
		t.Fatal("wrong review inserted")
	}
	save("draft-after")
	// The Review Center can shrink the Webview considerably. The composer
	// must keep its send controls in the visible pane even for multiline drafts.
	a.draft[a.current] += strings.Repeat("\nA review line", 12)
	narrow := ui.NewTester(a.View, 260, 520)
	narrow.SetRendering(false)
	for range 6 {
		narrow.Frame()
	}
	if send, ok := narrow.Find("Send message"); !ok || send.X+send.W > 260 || send.Y+send.H > 520 {
		t.Fatalf("narrow send control: %+v, present %v", send, ok)
	}
	if got, ok := tt.Find("Send message"); ok && got.X+got.W > 440 {
		t.Fatal("send button clipped")
	}
}

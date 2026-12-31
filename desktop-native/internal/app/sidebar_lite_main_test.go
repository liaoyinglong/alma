package app

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
)

func TestLiteMainChat(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	var mu sync.Mutex
	var calls []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/threads/reused" {
			fmt.Fprint(w, `{"id":"reused","title":"Reused","messages":[]}`)
			return
		}
		if r.URL.Path == "/api/threads/existing" {
			fmt.Fprint(w, `{"id":"existing","title":"Plans","messages":[]}`)
			return
		}
		if r.URL.RequestURI() != "/api/lite/main-chat" {
			if r.URL.Path == "/api/personal" || r.URL.Path == "/api/threads" && r.Method == "POST" {
				t.Errorf("unexpected %s %s", r.Method, r.URL)
			}
			http.NotFound(w, r)
			return
		}
		body, _ := io.ReadAll(r.Body)
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, r.Method+string(body))
		switch calls[len(calls)-1] {
		case "GET":
			if len(calls) == 1 {
				fmt.Fprint(w, `{"threadId":"existing"}`)
			} else {
				fmt.Fprint(w, `{"threadId":null}`)
			}
		case `POST{"threadId":"t1"}`:
			fmt.Fprint(w, `{"threadId":"t1"}`)
		case `POST{}`:
			fmt.Fprint(w, `{"threadId":"reused"}`)
		default:
			http.Error(w, "unexpected request", 400)
		}
	}))
	defer srv.Close()
	a, _ := liveApp()
	a.sidebarShown, a.sidebarMode = true, "project"
	a.threads = append(a.threads, api.Thread{ID: "existing", Title: "Plans", UpdatedAt: a.threads[0].UpdatedAt})
	a.client, a.connected = api.NewClient(srv.URL), true
	ch := make(chan func(), 256)
	a.post = func(fn func()) { ch <- fn }
	wait := func() {
		t.Helper()
		deadline := time.After(3 * time.Second)
		for a.sb.pers.lite.reading || a.sb.pers.lite.saving {
			select {
			case fn := <-ch:
				fn()
			case <-deadline:
				t.Fatal("main chat request did not finish")
			}
		}
	}
	a.sbPersonalFetch()
	a.sbPersonalFetch()
	wait()
	if !a.persThread("existing") || a.persMakeMainOffer(&a.threads[1]) || !a.persMakeMainOffer(&a.threads[0]) {
		t.Fatal("incorrect main chat or menu eligibility")
	}
	if vis := a.sbVisible(); !slices.Equal(vis, []int{0}) {
		t.Fatalf("main chat repeated in list: %v", vis)
	}
	click := func(width float32) {
		t.Helper()
		tt := ui.NewTester(a.View, int(width), 800)
		for range 4 {
			tt.Frame()
		}
		tt.SetRendering(true)
		tt.Frame()
		card, ok := tt.Find("Alma")
		if !ok || card.W <= 0 || card.X < 0 || card.X+card.W > width || card.Y < 0 || card.Y > 180 {
			t.Fatalf("missing or misplaced card at width %v: %+v", width, card)
		}
		tt.SetRendering(false)
		tt.ClickAt(card.X+card.W/2, card.Y+card.H/2)
		tt.Frame()
	}
	click(1200)
	if a.current != "existing" {
		t.Fatalf("card opened %q", a.current)
	}
	a.persMakeMain("t1")
	wait()
	if vis := a.sbVisible(); !a.persThread("t1") || !slices.Equal(vis, []int{1}) {
		t.Fatalf("old chat did not return to the list: %v", vis)
	}
	a.removeThread("t1")
	a.sbPersonalFetch()
	wait()
	if !a.persCardShown() || a.sidebarMainID() != "" {
		t.Fatal("missing unbound card")
	}
	click(840)
	if !a.sb.pers.lite.saving {
		t.Fatal("unbound card click did not request a chat")
	}
	a.liteMainSet("") // repeated click during the request
	wait()
	if a.current != "reused" || !a.persThread("reused") || !a.persCardShown() {
		t.Fatalf("server-selected chat not opened: %q", a.current)
	}
	a.persMakeMain("rejected")
	wait()
	if !a.persThread("reused") || a.current != "reused" {
		t.Fatal("failed switch lost the current binding")
	}
	a.handleEvent(ev("thread_updated", map[string]any{"id": "reused", "metadata": map[string]string{"gtdStatus": "archived"}}))
	a.sbPersonalFetch()
	wait()
	if !a.persCardShown() || a.sidebarMainID() != "" {
		t.Fatal("archiving did not refresh the binding")
	}
	mu.Lock()
	defer mu.Unlock()
	if !slices.Equal(calls, []string{"GET", `POST{"threadId":"t1"}`, "GET", "POST{}", `POST{"threadId":"rejected"}`, "GET"}) {
		t.Fatalf("unexpected requests: %q", calls)
	}
}

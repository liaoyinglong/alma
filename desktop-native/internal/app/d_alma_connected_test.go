package app

import (
	"context"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/clientidentity"
	"github.com/yetone/alma/desktop-native/internal/sidecar"
)

func TestDAlmaConnectedNative(t *testing.T) {
	manifest := os.Getenv("D_ALMA_TEST_FIXTURE_MANIFEST")
	if manifest == "" {
		t.Skip("requires separate isolated Go fixture server")
	}
	raw, err := os.ReadFile(manifest)
	if err != nil {
		t.Fatal(err)
	}
	var info struct{ Port, DataDir, Chat, Project string }
	if err = json.Unmarshal(raw, &info); err != nil {
		t.Fatal(err)
	}
	// The fixture path must contain exactly the generated synthetic data;
	// never connect this test to a production data directory.
	if !filepath.IsAbs(info.DataDir) || info.Chat == "" || info.Project == "" {
		t.Fatal("invalid fixture manifest")
	}
	port, err := strconv.Atoi(info.Port)
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("ALMA_DATA_DIR", info.DataDir)
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("ALMA_NATIVE_PREFS", filepath.Join(t.TempDir(), "prefs.json"))
	profile := os.Getenv("D_ALMA_FIXTURE_UI_PROFILE")
	if profile != "0" {
		profile = "1"
	}
	t.Setenv("ALMA_LITE", profile)
	clientidentity.Activate(true)
	defer clientidentity.Activate(false)
	clientidentity.SetCaptureFallback(false) // do not drive a real display from the fixture
	defer clientidentity.SetCaptureFallback(false)
	type live struct {
		a     *App
		tt    *ui.Tester
		posts chan func()
	}
	makeUI := func() *live {
		s, err := sidecar.AttachShared(context.Background(), port, "fixture-version")
		if err != nil || s.Owned {
			t.Fatal(s, err)
		}
		a := New()
		a.nw.scope = &nwScope{}
		posts := make(chan func(), 1024)
		a.post = func(fn func()) {
			select {
			case posts <- fn:
			case <-a.ctx.Done():
			}
		}
		a.Connect(s.BaseURL)
		return &live{a: a, tt: ui.NewTester(a.View, 1180, 820), posts: posts}
	}
	wait := func(x *live, check func() bool) {
		t.Helper()
		deadline := time.Now().Add(12 * time.Second)
		for time.Now().Before(deadline) {
			for n := 0; n < 100; n++ {
				select {
				case f := <-x.posts:
					f()
				default:
					goto frame
				}
			}
		frame:
			x.tt.Advance(50 * time.Millisecond)
			x.tt.Frame()
			if check() {
				return
			}
			time.Sleep(20 * time.Millisecond)
		}
		t.Fatalf("native fixture not ready: connected=%v threads=%v ws=%v current=%q texts=%v", x.a.connected, x.a.threadsReady, x.a.sb.wsLoaded, x.a.current, x.tt.Texts())
	}
	x := makeUI()
	y := makeUI()
	defer y.a.Close()
	// Both independent native client state machines open their own sockets,
	// fetch the same thread list and workspaces via the real running server.
	for _, z := range []*live{x, y} {
		wait(z, func() bool {
			return z.a.connected && z.a.threadsReady && z.a.threadByID(info.Chat) != nil && z.a.sb.wsLoaded
		})
		z.a.openThread(info.Chat)
		wait(z, func() bool { return z.a.state(info.Chat).data != nil && len(z.a.state(info.Chat).data.Messages) == 2 })
		wait(z, func() bool {
			return z.tt.HasText("Can both clients see the same project and conversation?") && z.tt.HasText("Shared project")
		})
	}
	x.a.Close()
	// Closed client does not stop backend or prevent independent client from
	// re-reading the persisted history and project. This is not an OS-level
	// two-window install test.
	y.a.fetchThread(info.Chat)
	wait(y, func() bool { return y.a.state(info.Chat).data != nil && len(y.a.state(info.Chat).data.Messages) == 2 })
	if dir := os.Getenv("ALMA_LITE_UI_SHOTS"); dir != "" {
		y.tt.SetRendering(true)
		y.tt.Frame()
		name := "d-alma-connected-shared-chat.png"
		if profile == "0" {
			name = "d-alma-connected-full-ui.png"
		}
		f, err := os.Create(filepath.Join(dir, name))
		if err != nil {
			t.Fatal(err)
		}
		if err = png.Encode(f, y.tt.Image()); err != nil {
			t.Fatal(err)
		}
		f.Close()
	}
}

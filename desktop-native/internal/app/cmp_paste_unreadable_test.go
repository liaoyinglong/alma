package app

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/api"
)

// The clipboard holds a picture that can't be read: the paste says so,
// where it seemed that the key did nothing (GitHub: #1351). An empty
// clipboard stays quiet.
func TestPasteOfAnUnreadablePictureSaysSo(t *testing.T) {
	a, _ := liveApp()
	a.cmpInit()
	took := false
	tt := ui.NewTester(func(c *ui.Context) {
		if ui.Button(c, "paste").Clicked() {
			took = a.cmpPaste(c.Services(), "t1", "", func(string) { t.Error("unexpected pasted content") })
		}
	}, 400, 200)
	tt.Click("paste")
	if took || len(a.toasts) != 0 {
		t.Fatalf("an empty clipboard: taken %v, %d toasts", took, len(a.toasts))
	}
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Lazy(transfer.PNG, func() ([]byte, error) {
		return nil, errors.New("no such bitmap")
	}))))
	tt.Click("paste")
	if !took || len(a.toasts) != 1 || !strings.Contains(a.toasts[0].title, "clipboard") {
		t.Fatalf("an unreadable picture: taken %v, toasts %+v", took, a.toasts)
	}
	if n := len(a.cmp.atts["t1"]); n != 0 {
		t.Fatalf("%d chips", n)
	}
}

// A picture file over the size that is drawn smaller goes as a file, where
// it was refused with "exceeds 10MB limit".
func TestHugePictureGoesAsAFile(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	a, _ := liveApp()
	a.cmpInit()
	a.client = api.NewClient(srv.URL)
	q := make(chan func(), 64)
	a.post = func(f func()) { q <- f }
	path := filepath.Join(t.TempDir(), "poster.png")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Truncate(path, cmpMaxBytes+1); err != nil {
		t.Fatal(err)
	}
	a.cmpAddPath("t1", path)
	// cmpReservePaths immediately reserves an uploading chip. Wait for
	// cmpReadPath's replacement, not just the placeholder's existence.
	settled := func() bool {
		atts := a.cmp.atts["t1"]
		return len(atts) == 1 && !atts[0].uploading
	}
	for deadline := time.After(10 * time.Second); !settled() && len(a.toasts) == 0; {
		select {
		case f := <-q:
			f()
		case <-deadline:
			t.Fatal("attachment did not settle")
		}
	}
	if len(a.toasts) != 0 {
		t.Fatalf("refused: %s", a.toasts[0].title)
	}
	if at := a.cmp.atts["t1"][0]; at.uploading || at.failed || at.filePath != path || at.name != "poster.png" || at.size != cmpMaxBytes+1 || at.mediaType != "application/octet-stream" || cmpBitmap(at.mediaType) {
		t.Fatalf("chip %+v", at)
	}
}

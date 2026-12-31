package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/egoist/mygo/transfer"
	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
)

func TestComposerImageReferenceNative(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	t.Setenv("ALMA_NATIVE_PREFS", filepath.Join(t.TempDir(), "prefs.json"))
	r := newHoldRig(t)
	r.serve(t)
	a, key := r.a, "t1"
	a.cmpInit()
	var redGate = make(chan struct{})
	var sequence atomic.Int32
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/api/attachments/image" {
			http.NotFound(w, req)
			return
		}
		b, _ := io.ReadAll(req.Body)
		img, _, err := image.Decode(bytes.NewReader(b))
		if err != nil {
			http.Error(w, "bad image", 400)
			return
		}
		r, g, bl, _ := img.At(0, 0).RGBA()
		name := "green"
		if r > g && r > bl {
			name = "red"
			select {
			case <-redGate:
			case <-req.Context().Done():
				return
			}
		} else if bl > r && bl > g {
			name = "blue"
		}
		fmt.Fprintf(w, `{"url":%q,"mediaType":%q}`, srv.URL+"/fixture/"+name+"-"+fmt.Sprint(sequence.Add(1)), req.Header.Get("Content-Type"))
	}))
	defer func() {
		select {
		case <-redGate:
		default:
			close(redGate)
		}
		srv.Close()
	}()
	a.client = api.NewClient(srv.URL)
	a.defaultModel = "p:m"
	a.draft[key] = "对比这里"
	picture := func(h int, col color.RGBA) []byte {
		m := image.NewRGBA(image.Rect(0, 0, 320, h))
		for y := 0; y < h; y++ {
			for x := 0; x < 320; x++ {
				m.SetRGBA(x, y, col)
			}
		}
		var buf bytes.Buffer
		if e := png.Encode(&buf, m); e != nil {
			t.Fatal(e)
		}
		return buf.Bytes()
	}
	red := picture(200, color.RGBA{220, 40, 40, 255})
	blue := picture(2800, color.RGBA{30, 80, 220, 255})
	green := picture(200, color.RGBA{40, 220, 40, 255})
	tt := ui.NewTester(a.View, 1100, 760)
	frame := func() { r.drain(); tt.Frame(); tt.Advance(20 * time.Millisecond) }
	for range 3 {
		frame()
	}
	a.cmp.caret, a.cmp.caretKey = 2, key
	for range 3 {
		frame()
	}
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.PNG, red))))
	tt.Key(ui.Cmd, ui.KeyV)
	for range 3 {
		frame()
	}
	if got := a.draft[key]; got != "对比 [#image1] 这里" {
		t.Fatalf("paste at unicode caret = %q", got)
	}
	// A Finder file-list paste preserves OS order even while image 1 is
	// still uploading. The non-image file has no image reference.
	dir := t.TempDir()
	note, tall, normal := filepath.Join(dir, "notes.txt"), filepath.Join(dir, "tall.png"), filepath.Join(dir, "normal.png")
	for p, b := range map[string][]byte{note: []byte("notes"), tall: blue, normal: green} {
		if err := os.WriteFile(p, b, 0600); err != nil {
			t.Fatal(err)
		}
	}
	a.cmp.caret, a.cmp.caretKey = len([]rune(a.draft[key])), key
	for range 3 {
		frame()
	}
	tt.SetClipboardData(transfer.New(transfer.NewItem(transfer.Bytes(transfer.FileList, []byte("file://"+note+"\nfile://"+tall+"\nfile://"+normal)))))
	tt.Command("paste")
	for range 3 {
		frame()
	}
	until := func(why string, ok func() bool) {
		t.Helper()
		for stop := time.Now().Add(20 * time.Second); ; {
			frame()
			if ok() {
				return
			}
			if time.Now().After(stop) {
				t.Fatalf("%s: draft %q chips %d", why, a.draft[key], len(a.cmp.atts[key]))
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	until("later uploads finish before the first", func() bool {
		l := a.cmp.atts[key]
		return len(l) == 4 && l[0].uploading && !l[1].uploading && !l[2].uploading && !l[3].uploading
	})
	if got := a.draft[key]; got != "对比 [#image1] 这里 [#image2] [#image3] " {
		t.Fatalf("file list paste = %q", got)
	}
	close(redGate)
	until("all uploads", func() bool { return !a.ux24Uploading(key) })
	l := a.cmp.atts[key]
	if l[0].imageNumber != 1 || l[1].imageNumber != 0 || l[2].imageNumber != 2 || l[3].imageNumber != 3 || len(l[2].slices) < 2 ||
		!strings.Contains(l[0].dataURL, "/red-") || !strings.Contains(l[2].dataURL, "/blue-") || !strings.Contains(l[3].dataURL, "/green-") {
		t.Fatalf("wrong image association: %+v", l)
	}
	for _, tok := range []string{"[#image1]", "[#image2]", "[#image3]", "notes.txt"} {
		if !tt.HasText(tok) {
			t.Fatalf("missing chip %s (%v)", tok, tt.Texts())
		}
	}
	shot := func(file string) {
		if d := os.Getenv("ALMA_IMAGE_REF_SHOTS"); d != "" {
			tt.SetRendering(true)
			defer tt.SetRendering(false)
			tt.Frame()
			f, err := os.Create(filepath.Join(d, file+".png"))
			if err != nil {
				t.Fatal(err)
			}
			defer f.Close()
			if err := png.Encode(f, tt.Image()); err != nil {
				t.Fatal(err)
			}
		}
	}
	shot("image-references-light")
	a.themeSetting = "dark"
	tt.SetDark(true)
	tt.SetSize(700, 650)
	for range 3 {
		frame()
	}
	shot("image-references-dark")
	// Remove the middle image, then undo: existing references never
	// change identity, and both the token and the slices are restored.
	before := a.draft[key]
	a.ux27RemoveAtt(key, l[2])
	if strings.Contains(a.draft[key], "[#image2]") || !strings.Contains(a.draft[key], "[#image3]") {
		t.Fatalf("dangling/remapped reference: %q", a.draft[key])
	}
	for range 3 {
		frame()
	}
	shot("image-references-removed")
	if !a.ux27Restore(key, a.draft[key]) || a.draft[key] != before || a.cmp.atts[key][2] != l[2] {
		t.Fatal("undo didn't restore token and attachment")
	}
	// Send through the actual socket transport; no synthetic model.
	a.cmpSend(key, "generate_response", a.draft[key], a.cmpTakeReadyAtts(key, true), nil)
	r.until(t, "image prompt socket frame", func() bool { return r.arrived() > 0 })
	r.mu.Lock()
	wire := r.got[0]
	r.mu.Unlock()
	var event struct {
		Data struct {
			UserMessage api.UIMessage `json:"userMessage"`
		} `json:"data"`
	}
	if err := json.Unmarshal([]byte(wire), &event); err != nil {
		t.Fatal(err)
	}
	parts := event.Data.UserMessage.Parts
	if len(parts) != 4+len(l[2].slices) || parts[0].Text != strings.TrimSpace(before) || parts[1].ImageNumber != 1 || parts[2].Text != note {
		t.Fatalf("wire order: %s", wire)
	}
	for i, p := range parts[3 : len(parts)-1] {
		if p.ImageNumber != 2 || p.ImageSlice != i+1 || p.ImageSliceCount != len(l[2].slices) {
			t.Fatalf("slice metadata: %+v", p)
		}
	}
	if p := parts[len(parts)-1]; p.ImageNumber != 3 || p.ImageSliceCount != 0 {
		t.Fatalf("last image: %+v", p)
	}
}

func TestComposerImageRefsStableDeletionAndEdit(t *testing.T) {
	a, _ := liveApp()
	a.cmpInit()
	key := "t1"
	for _, name := range []string{"one.png", "two.png", "three.png"} {
		a.cmpAppend(key, &cmpAtt{name: name, mediaType: "image/png", dataURL: "http://127.0.0.1:1/" + name})
	}
	a.draft[key] = "[#image1] [#image2] [#image3]"
	a.ux27RemoveAtt(key, a.cmp.atts[key][1])
	a.cmpAppend(key, &cmpAtt{name: "four.png", mediaType: "image/png", dataURL: "http://127.0.0.1:1/four"})
	if a.cmp.atts[key][2].imageNumber != 4 || a.draft[key] != "[#image1] [#image3]" {
		t.Fatalf("number reused: %q %+v", a.draft[key], a.cmp.atts[key])
	}
	parts := cmpParts(a.draft[key], a.cmp.atts[key])
	m := api.Message{ID: "edit", Message: api.UIMessage{Parts: parts}}
	a.w4EditStart(key, &m)
	for i, n := range []int{1, 3, 4} {
		if a.cmp.atts[key][i].imageNumber != n {
			t.Fatalf("edit lost number %d", n)
		}
	}
	a.cmpAppend(key, &cmpAtt{name: "five.png", mediaType: "image/png", dataURL: "http://127.0.0.1:1/five"})
	if a.cmp.atts[key][3].imageNumber != 5 {
		t.Fatal("edit reused image number")
	}
	a.cmpTakeReadyAtts(key, true)
	a.draft[key] = "" // the real composer clears its submitted text at the same time
	a.cmpAppend(key, &cmpAtt{name: "fresh.png", mediaType: "image/png", dataURL: "http://127.0.0.1:1/fresh"})
	if a.cmp.atts[key][0].imageNumber != 1 {
		t.Fatal("new message did not reset")
	}
}

func TestComposerImageReferenceQueuedMessagesStaySeparate(t *testing.T) {
	r := newHoldRig(t)
	r.serve(t)
	a, key := r.a, "t1"
	a.cmpInit()
	for _, name := range []string{"red", "blue"} {
		a.cmpAppend(key, &cmpAtt{name: name + ".png", mediaType: "image/png", dataURL: "http://127.0.0.1:1/" + name})
		a.cmpEnqueue(key, "inspect "+name+" [#image1]", a.cmpTakeReadyAtts(key, true))
	}
	a.cmpFlushAll(key)
	r.until(t, "first queue row sent", func() bool { return r.arrived() >= 1 })
	if len(a.cmp.queue[key]) != 1 {
		t.Fatal("send-all combined incompatible image namespaces")
	}
	a.cmpFlush(key)
	r.until(t, "second queue row sent", func() bool { return r.arrived() >= 2 })
	r.mu.Lock()
	got := append([]string(nil), r.got...)
	r.mu.Unlock()
	for i, color := range []string{"red", "blue"} {
		var event struct {
			Data struct {
				UserMessage api.UIMessage `json:"userMessage"`
			} `json:"data"`
		}
		if err := json.Unmarshal([]byte(got[i]), &event); err != nil {
			t.Fatal(err)
		}
		parts := event.Data.UserMessage.Parts
		if len(parts) != 2 || parts[0].Text != "inspect "+color+" [#image1]" || parts[1].ImageNumber != 1 || !strings.HasSuffix(parts[1].URL, color) {
			t.Fatalf("queue row has ambiguous image labels: %s", got[i])
		}
	}
}

func TestImageReferenceSliceEditUsesMetadata(t *testing.T) {
	a, _ := liveApp()
	m := &api.Message{ID: "edit", Message: api.UIMessage{Parts: []api.Part{
		{Type: "text", Text: "compare [#image3]"},
		{Type: "file", MediaType: "image/png", URL: "http://127.0.0.1:1/partA", Filename: "first.png", ImageNumber: 3, ImageSlice: 1, ImageSliceCount: 2},
		{Type: "file", MediaType: "image/png", URL: "http://127.0.0.1:1/partB", Filename: "second.png", ImageNumber: 3, ImageSlice: 2, ImageSliceCount: 2},
	}}}
	atts := a.w4EditAtts(m)
	if len(atts) != 1 || atts[0].imageNumber != 3 || len(atts[0].slices) != 2 {
		t.Fatalf("metadata slices not grouped: %+v", atts)
	}
	parts := cmpParts("", atts)
	for i, p := range parts {
		if p.ImageNumber != 3 || p.ImageSlice != i+1 || p.ImageSliceCount != 2 {
			t.Fatalf("renumbered edit: %+v", p)
		}
	}
}

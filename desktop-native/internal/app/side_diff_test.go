package app

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/herdr"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

func TestSideDiffAlignment(t *testing.T) {
	old := "keep\nold one\nold two\nanchor\nremove\nlast\n"
	next := "keep\nnew one\nanchor\nlast\ninsert one\ninsert two\n"
	d := sideDiffSnapshot("src/a.ts", "excerpt", old, next, 10, nil)
	if d.added != 3 || d.deleted != 3 || len(d.rows) != 8 || len(d.changes) != 3 {
		t.Fatalf("bad alignment %d %d %d %v", d.added, d.deleted, len(d.rows), d.changes)
	}
	var left, right []string
	ln, rn := 10, 10
	for _, r := range d.rows {
		if r.left.present {
			if r.left.number != ln {
				t.Fatalf("old got %d want %d", r.left.number, ln)
			}
			ln++
			left = append(left, r.left.text)
		}
		if r.right.present {
			if r.right.number != rn {
				t.Fatalf("new got %d want %d", r.right.number, rn)
			}
			rn++
			right = append(right, r.right.text)
		}
	}
	if strings.Join(left, "\n")+"\n" != old || strings.Join(right, "\n")+"\n" != next {
		t.Fatal("a source line was lost or repeated")
	}
	if d.rows[2].right.present || d.rows[4].right.present || d.rows[6].left.present {
		t.Fatal("missing peer must remain absent")
	}
	cached := artDiffLines("previous", "wrong")
	refreshed := sideDiffSnapshot("x", "recorded", "previous", "correct", 1, &cached)
	if refreshed.rows[0].right.text != "correct" {
		t.Fatal("stale inline tool-call cache leaked into expanded comparison")
	}
	// A genuine empty file line is present, even though its text is empty.
	blank := sideDiffSnapshot("x", "excerpt", "a\n\nb\n", "a\n\nc\n", 1, nil)
	if !blank.rows[1].left.present || !blank.rows[1].right.present || blank.rows[1].left.text != "" {
		t.Fatal("blank context became a placeholder")
	}
	// Intraline emphasis must preserve Unicode rune boundaries and syntax runs.
	a, b := "const 值 = \"旧\";", "const 值 = \"新\";"
	as, ae, bs, be := sideDiffChangedRange(a, b)
	if a[as:ae] != "旧" || b[bs:be] != "新" || !utf8.ValidString(a[:as]) {
		t.Fatalf("bad unicode emphasis %d:%d %d:%d", as, ae, bs, be)
	}
	sp := []ui.Span{{Text: "const 值 = ", Color: ui.Hex("#ff0000")}, {Text: "\"旧\";", Color: ui.Hex("#00ff00")}}
	marked := sideDiffMarkSpans(sp, as, ae, ui.Hex("#222222"))
	var joined string
	for _, x := range marked {
		joined += x.Text
		if x.Background == ui.Hex("#222222") && x.Text != "旧" {
			t.Fatalf("unexpected emphasis %+v", x)
		}
	}
	if joined != a || sp[1].Background == ui.Hex("#222222") {
		t.Fatal("syntax spans mutated or lost")
	}
}

func TestSideDiffEOLGitAndLimits(t *testing.T) {
	d := sideDiffSnapshot("src/a.txt", "snapshot", "one\r\ntwo", "one\ntwo\n", 1, nil)
	if len(d.rows) != 4 || len(d.changes) != 2 || !strings.Contains(d.rows[0].header, "Final newline") || !strings.Contains(d.rows[1].header, "CRLF") {
		t.Fatalf("EOL metadata missing: %+v", d.rows)
	}
	if !d.rows[3].left.noEOL || d.rows[3].right.noEOL {
		t.Fatal("independent EOL marker missing")
	}
	patch := "diff --git a/a.ts b/a.ts\n--- a/a.ts\n+++ b/a.ts\n@@ -10,3 +12,4 @@\n ctx\n-old\n+one\n+two\n end\n@@ -30 +33 @@\n-before\n\\ No newline at end of file\n+after\n\\ No newline at end of file\n"
	f := artGParseSingle(patch)
	g := sideDiffGit("a.ts", "supplied hunks", "Index", "Working tree", &f)
	if g.added != 3 || g.deleted != 2 || len(g.rows) != 7 || len(g.changes) != 2 {
		t.Fatalf("bad patch projection %d %d %d", g.added, g.deleted, len(g.rows))
	}
	if g.rows[1].left.number != 10 || g.rows[1].right.number != 12 || g.rows[3].left.present || g.rows[3].right.number != 14 {
		t.Fatalf("bad hunk numbering %+v", g.rows)
	}
	if !strings.HasPrefix(g.rows[5].header, "⋯") || g.rows[6].left.number != 30 || g.rows[6].right.number != 33 || !g.rows[6].left.noEOL || !g.rows[6].right.noEOL {
		t.Fatalf("hunk gap / terminal newline lost %+v", g.rows)
	}
	if len(f.chunks[1].lines) != 2 {
		t.Fatal("trailing patch LF manufactured a context line")
	}
	newfile := artGParseSingle("@@ -0,0 +1,2 @@\n+one\n+two\n")
	n := sideDiffGit("new.txt", "hunks", "Before", "After", &newfile)
	if n.rows[1].left.present || n.rows[1].right.number != 1 || n.rows[2].right.number != 2 {
		t.Fatal("new file was misnumbered")
	}
	del := artGParseSingle("@@ -1,2 +0,0 @@\n-one\n-two\n")
	x := sideDiffGit("deleted", "hunks", "Before", "After", &del)
	if x.rows[1].right.present || x.rows[2].left.number != 2 {
		t.Fatal("deleted file was misnumbered")
	}
	huge := sideDiffSnapshot("large.txt", "excerpt", "", strings.Repeat("row\n", sideDiffMaxRows+500), 1, nil)
	if !huge.truncated || huge.added != sideDiffMaxRows+500 || len(huge.rows) > sideDiffMaxRows || len(huge.unified) > sideDiffMaxRows {
		t.Fatal("unsafe or dishonest oversized projection")
	}
	lo, hi := sideDiffVisible(len(huge.rows), 40000*sideDiffRowH, 630)
	if lo <= 0 || hi-lo > 70 {
		t.Fatalf("virtual window %d..%d", lo, hi)
	}
}

func sideDiffFixtureText() (string, string) {
	old := []string{"export type Request = {", "  endpoint: string;", "  timeout: number;", "};", "", "export function request(input: Request) {", "  const timeout = 1_000;", "  const method = \"GET\";", "  return fetch(input.endpoint, { method });", "}", ""}
	next := []string{"export type Request = {", "  endpoint: string;", "  timeoutMs: number;", "  headers?: Record<string, string>;", "};", "", "export function request(input: Request) {", "  const timeout = input.timeoutMs;", "  const method = \"POST\";", "  const headers = input.headers ?? {};", "  return fetch(input.endpoint, { method, headers });", "}", ""}
	long := "// Trace context: " + strings.Repeat("request.scope.", 18)
	old = append(old[:5], append([]string{long}, old[5:]...)...)
	next = append(next[:6], append([]string{long}, next[6:]...)...)
	for i := 0; i < 45; i++ {
		line := fmt.Sprintf("// Context: existing configuration %02d", i)
		old = append(old, line)
		next = append(next, line)
	}
	old = append(old, "export const retries = 2;", "export const cache = false;", "")
	next = append(next, "export const retries = 4;", "export const cache = true;", "")
	return strings.Join(old, "\n"), strings.Join(next, "\n")
}

func sideDiffClick(t *testing.T, tt *ui.Tester, text string) {
	t.Helper()
	// The modal paints after the underlying dock; pick its last matching
	// actual control, not another obscured Close button in the dock.
	rs := tt.FindAll(text)
	if len(rs) == 0 {
		t.Fatalf("missing click %s: %v", text, tt.Texts())
	}
	r := rs[0]
	if text == "Close" {
		r = rs[len(rs)-1]
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	for range 3 {
		tt.Advance(100 * time.Millisecond)
		tt.Frame()
	}
}
func sideDiffNeed(t *testing.T, tt *ui.Tester, text string) ui.Rect {
	t.Helper()
	rs := tt.FindAll(text)
	if len(rs) == 0 {
		t.Fatalf("missing %q among %v", text, tt.Texts())
	}
	return rs[len(rs)-1]
}

func TestSideDiffSimilarityPadding(t *testing.T) {
	old, next := sideDiffFixtureText()
	d := sideDiffSnapshot("request.ts", "excerpt", old, next, 1, nil)
	found, insert := false, false
	for _, r := range d.rows {
		if strings.Contains(r.left.text, "return fetch") {
			if !strings.Contains(r.right.text, "return fetch") {
				t.Fatalf("return paired with unrelated insertion: %+v", r)
			}
			found = true
		}
		if strings.Contains(r.right.text, "const headers =") {
			if r.left.present {
				t.Fatalf("inserted headers should have absent peer: %+v", r)
			}
			insert = true
		}
	}
	if !found || !insert {
		t.Fatal("expected paired return and independent insertion")
	}
	// Bound the optional similarity table: large replacement runs remain
	// in deterministic source order without quadratic work.
	a, b := make([]sideDiffCell, 1000), make([]sideDiffCell, 999)
	pairs := sideDiffPairs(a, b)
	if len(pairs) != 1000 || pairs[998] != (sideDiffPair{998, 998}) || pairs[999] != (sideDiffPair{999, -1}) {
		t.Fatal("large run fallback lost a source row")
	}
}

func TestSideDiffChangesNative(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	old, next := sideDiffFixtureText()
	for _, dark := range []bool{false, true} {
		t.Run(fmt.Sprint(dark), func(t *testing.T) {
			a := New()
			defer a.Close()
			p := theme.Light()
			label := "light"
			if dark {
				p = theme.Dark()
				label = "dark"
			}
			raw, _ := json.Marshal(artDiffChange{Type: "edit", FilePath: "src/http/request.ts", OldString: old, NewString: next, ToolCallID: "tool1"})
			s := &artState{threadID: "fixture", fileWrites: []json.RawMessage{raw}}
			s.diff = artDiffState{thread: s.threadID, loaded: true, expanded: map[string]bool{}, diffs: map[string]*artDiffResult{}, nextAt: time.Now().Add(time.Hour)}
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Fill().Background(p.Background).Children(func() { ui.Column(c).Width(360).FillHeight().Children(func() { a.artChangesTab(c, p, s) }) })
				a.sideDiffOverlay(c, p)
			}, 1360, 850)
			if tt.HasText("timeoutMs: number;") {
				t.Fatal("legacy inline content visible before comparison")
			}
			sideDiffClick(t, tt, "request.ts")
			if a.sideDiff == nil {
				t.Fatal("Changes action did not open the real comparison")
			}
			sideDiffNeed(t, tt, "Before")
			sideDiffNeed(t, tt, "After")
			l := sideDiffNeed(t, tt, "  timeout: number;")
			r := sideDiffNeed(t, tt, "  timeoutMs: number;")
			if l.X >= r.X || l.Y != r.Y {
				t.Fatalf("rows not aligned: %+v %+v", l, r)
			}
			returnBefore := sideDiffNeed(t, tt, "  return fetch(input.endpoint, { method });")
			returnAfter := sideDiffNeed(t, tt, "  return fetch(input.endpoint, { method, headers });")
			if returnBefore.Y != returnAfter.Y {
				t.Fatalf("similar return statements not aligned: %+v %+v", returnBefore, returnAfter)
			}
			inserted := sideDiffNeed(t, tt, "  const headers = input.headers ?? {};")
			if inserted.Y >= returnAfter.Y || inserted.Y <= l.Y {
				t.Fatal("insertion misplaced in paired view")
			}
			artThumbShot(t, tt, "side-diff-changes-"+label)
			hs := sideDiffNeed(t, tt, "Scroll both code panes horizontally")
			tt.ClickAt(hs.X+hs.W*0.8, hs.Y+hs.H/2)
			tt.Frame()
			if a.sideDiff.x <= 0 {
				t.Fatalf("linked horizontal position did not move: %+v", hs)
			}
			tt.ClickAt(hs.X+1, hs.Y+hs.H/2)
			tt.Frame()
			for i := 1; i < len(a.sideDiff.doc.changes); i++ {
				sideDiffClick(t, tt, "Next change")
				if a.sideDiff.nav != i {
					t.Fatalf("next change failed: %d want %d", a.sideDiff.nav, i)
				}
			}
			if a.sideDiff.sc.Y <= 0 {
				t.Fatal("next change did not scroll both panes")
			}
			sideDiffNeed(t, tt, "export const retries = 4;")
			artThumbShot(t, tt, "side-diff-next-"+label)
			sideDiffClick(t, tt, "Previous change")
			if a.sideDiff.nav >= len(a.sideDiff.doc.changes)-1 {
				t.Fatal("previous did not navigate")
			}
			sideDiffClick(t, tt, "Unified")
			sideDiffNeed(t, tt, "Before / After")
			artThumbShot(t, tt, "side-diff-unified-"+label)
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			if a.sideDiff != nil {
				t.Fatal("Escape did not close comparison")
			}
		})
	}
}

// Actual Git creates the two patches in a fresh throwaway repo. The
// production pending/commit UI consumes precisely those supplied hunks.
func TestSideDiffGitNative(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	root := t.TempDir()
	global := filepath.Join(root, "global-config")
	if err := os.WriteFile(global, nil, 0600); err != nil {
		t.Fatal(err)
	}
	run := func(args ...string) string {
		t.Helper()
		cmd := exec.Command("git", append([]string{"-c", "user.name=Fixture", "-c", "user.email=fixture@example.invalid", "-c", "commit.gpgsign=false"}, args...)...)
		cmd.Dir = root
		cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "GIT_CONFIG_GLOBAL="+global)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v %s", args, err, out)
		}
		return string(out)
	}
	old, next := sideDiffFixtureText()
	run("init", "-q", "-b", "main")
	path := filepath.Join(root, "request.ts")
	if err := os.WriteFile(path, []byte(old), 0600); err != nil {
		t.Fatal(err)
	}
	run("add", "request.ts")
	run("commit", "-q", "-m", "before")
	if err := os.WriteFile(path, []byte(next), 0600); err != nil {
		t.Fatal(err)
	}
	unstaged := run("diff", "--unified=3", "--", "request.ts")
	run("add", "request.ts")
	staged := run("diff", "--cached", "--unified=3", "--", "request.ts")
	run("commit", "-q", "-m", "Update request option and retry policy")
	hash := strings.TrimSpace(run("rev-parse", "HEAD"))
	commit := run("show", "--format=", "--unified=3", hash)
	for _, fixture := range []struct {
		name, patch    string
		staged, commit bool
	}{
		{"working-tree", unstaged, false, false}, {"staged", staged, true, false}, {"commit", commit, false, true},
	} {
		t.Run(fixture.name, func(t *testing.T) {
			a := New()
			defer a.Close()
			a.current = "fixture-chat"
			p := theme.Dark()
			s := &artState{wsID: "fixture"}
			s.gitp.ws = s.wsID
			s.gitp.fileBusy = map[string]bool{}
			jobs := make(chan func(), 32)
			a.post = func(fn func()) { jobs <- fn }
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if !strings.HasSuffix(r.URL.Path, "/git/diff") {
					http.NotFound(w, r)
					return
				}
				if r.URL.Query().Get("path") != "request.ts" || (r.URL.Query().Get("staged") == "true") != fixture.staged {
					t.Errorf("wrong Git patch request %s", r.URL.String())
				}
				json.NewEncoder(w).Encode(map[string]any{"diff": fixture.patch})
			}))
			defer srv.Close()
			a.client = api.NewClient(srv.URL)
			f := api.ArtGitChange{Path: "request.ts", Status: "modified", Staged: fixture.staged}
			if fixture.commit {
				s.gitp.selCommit, s.gitp.detailFor = hash, hash
				s.gitp.detail = &api.ArtGitCommitDetail{ArtGitCommit: api.ArtGitCommit{Hash: hash, ShortHash: hash[:7], Message: "Update request option and retry policy", Author: "Fixture", AuthorEmail: "fixture@example.invalid"}, Diff: fixture.patch}
			}
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Fill().Background(p.Background).Children(func() {
					ui.Column(c).Width(420).FillHeight().Children(func() {
						if fixture.commit {
							a.artGCommitDetail(c, p, s)
						} else if s.gitp.selFile != nil {
							a.artGFileDiff(c, p, s)
						} else {
							a.artGFileItem(c, p, s, f)
						}
					})
				})
				a.sideDiffOverlay(c, p)
			}, 1280, 800)
			if tt.HasText("timeoutMs: number;") {
				t.Fatal("legacy Git diff visible before comparison")
			}
			sideDiffClick(t, tt, "Compare request.ts")
			for deadline := time.Now().Add(3 * time.Second); a.sideDiff == nil && time.Now().Before(deadline); {
				select {
				case fn := <-jobs:
					fn()
				default:
					time.Sleep(5 * time.Millisecond)
				}
				tt.Frame()
				tt.Advance(30 * time.Millisecond)
			}
			tt.Frame()
			if a.sideDiff == nil || len(a.sideDiff.doc.changes) < 2 || !strings.Contains(a.sideDiff.doc.scope, "supplied hunks") {
				t.Fatal("actual Git compare missing or not labelled")
			}
			b, af := "Index", "Working tree"
			if fixture.staged {
				b, af = "HEAD", "Index"
			}
			if fixture.commit {
				b, af = "Parent", "Commit"
			}
			sideDiffNeed(t, tt, "Before · "+b)
			sideDiffNeed(t, tt, "After · "+af)
			artThumbShot(t, tt, "side-diff-git-"+fixture.name)
			if fixture.staged {
				sideDiffClick(t, tt, "Select After line 3")
				if err := tt.ClickWith(ui.Shift, "Select After line 4"); err != nil {
					t.Fatal(err)
				}
				tt.Frame()
				sideDiffClick(t, tt, "Copy selection")
				if got := tt.Clipboard(); got != "  timeoutMs: number;\n  headers?: Record<string, string>;" {
					t.Fatalf("copied wrong lines %q", got)
				}
				artThumbShot(t, tt, "side-diff-selection")
				sideDiffClick(t, tt, "Quote selection")
				if q := a.tk.quote; q == nil || q.filePath != "request.ts" || q.start != 3 || q.end != 4 || q.content != tt.Clipboard() {
					t.Fatalf("wrong real Git quote %+v", q)
				}
			} else {
				sideDiffClick(t, tt, "Close")
			}
			if a.sideDiff != nil {
				t.Fatal("Close did not dismiss")
			}
		})
	}
}

func TestSideDiffInlineNarrowNative(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	a := New()
	defer a.Close()
	p := theme.Light()
	old, next := sideDiffFixtureText()
	tt := ui.NewTester(func(c *ui.Context) {
		ui.Column(c).Fill().Background(p.Background).Padding(16).Children(func() {
			a.w6DiffChanges(c, p, "side-diff-inline", []hdcChange{{old: old, new: next, at: diffAt{line: 7}}}, w6DiffOpts{path: "src/http/request.ts"})
		})
		a.sideDiffOverlay(c, p)
	}, 600, 720)
	if tt.HasText("timeoutMs: number;") {
		t.Fatal("old inline code in Lite chat")
	}
	sideDiffClick(t, tt, "Compare src/http/request.ts")
	sideDiffNeed(t, tt, "Unified · narrow")
	sideDiffNeed(t, tt, "Before / After")
	if a.sideDiff.doc.rows[0].left.number != 7 {
		t.Fatal("tool-reported line offset lost")
	}
	artThumbShot(t, tt, "side-diff-narrow")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if a.sideDiff != nil {
		t.Fatal("Escape failed")
	}
}

func TestSideDiffVirtualNative(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	a := New()
	defer a.Close()
	p := theme.Dark()
	var b strings.Builder
	for i := 0; i < 15000; i++ {
		fmt.Fprintf(&b, "line %05d\n", i)
	}
	a.sideDiffOpen(sideDiffSnapshot("large.txt", "recorded new file", "", b.String(), 1, nil))
	tt := ui.NewTester(func(c *ui.Context) { ui.Box(c).Fill().Background(p.Background); a.sideDiffOverlay(c, p) }, 1200, 800)
	tt.Frame()
	if a.sideDiff.built > 100 {
		t.Fatalf("view built %d rows", a.sideDiff.built)
	}
	sideDiffClick(t, tt, "Select After line 1")
	a.sideDiff.sc.Y = 14900 * sideDiffRowH
	tt.Frame()
	tt.Frame()
	if a.sideDiff.built > 100 || a.sideDiff.sc.Y <= 0 {
		t.Fatalf("not virtualized or not scrollable: %d %f", a.sideDiff.built, a.sideDiff.sc.Y)
	}
	sideDiffNeed(t, tt, "line 14900")
	if err := tt.ClickWith(ui.Shift, "Select After line 14901"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	sideDiffClick(t, tt, "Copy selection")
	got := tt.Clipboard()
	if strings.Count(got, "\n") != 14900 || !strings.HasPrefix(got, "line 00000\n") || !strings.HasSuffix(got, "line 14900") {
		t.Fatalf("range across virtualized rows lost/reordered: %d lines", strings.Count(got, "\n")+1)
	}
}

// Every actual tool/record entrypoint uses the single modal in Lite.
// No duplicate +/- old/new code is constructed below its compact row.
func TestSideDiffAllEntryPoints(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	old, next := "const recordBefore = 1;\n", "const recordAfter = 2;\n"
	file := "src/example.ts"
	edit := rfPart(t, `{"type":"tool-Edit","toolCallId":"edit-fixture","state":"output-available","input":{"file_path":"src/example.ts","old_string":"const recordBefore = 1;\n","new_string":"const recordAfter = 2;\n"},"output":{"file_path":"src/example.ts","replacements":1,"start_line":14}}`)
	write := rfPart(t, `{"type":"tool-Write","toolCallId":"write-fixture","state":"output-available","input":{"file_path":"src/example.ts","content":"const recordAfter = 2;\n"},"output":"ok"}`)
	acp := rfPart(t, `{"type":"tool-update","toolCallId":"acp-fixture","state":"output-available","input":{},"output":[{"type":"diff","path":"src/example.ts","oldText":"const recordBefore = 1;\n","newText":"const recordAfter = 2;\n"}]}`)
	f := hdcChangedFile{path: file, add: 2, del: 2, changes: []hdcChange{{old: old, new: next}, {old: "const recordAfter = 2;\n", new: "const recordFinal = 3;\n"}}}
	tests := []struct {
		name, click string
		draw        func(*App, *ui.Context, *theme.Palette)
		multi       bool
	}{
		{"edit", "Compare " + file, func(a *App, c *ui.Context, p *theme.Palette) { a.toolBlockBody(c, p, &edit) }, false},
		{"write", "Compare " + file, func(a *App, c *ui.Context, p *theme.Palette) { a.toolBlockBody(c, p, &write) }, false},
		{"acp", "Compare " + file, func(a *App, c *ui.Context, p *theme.Palette) { a.toolBlockBody(c, p, &acp) }, false},
		{"activity-rail", "Compare " + file, func(a *App, c *ui.Context, p *theme.Palette) { a.msgDiffBare(c, p, &edit, "Edit") }, false},
		{"changed-files", "example.ts", func(a *App, c *ui.Context, p *theme.Palette) { a.w5ChangedRow(c, p, "fixture", &f, "") }, true},
		{"herdr-changed-files", "example.ts", func(a *App, c *ui.Context, p *theme.Palette) {
			ps := &hdcPaneSt{key: "fixture"}
			a.hdcChangedShown = map[string]bool{hdcChangedKey(ps, "id"): true}
			a.hdcChangedCard(c, p, ps, "id", []hdcChangedFile{f})
		}, true},
		{"outputs-record", "Compare " + file, func(a *App, c *ui.Context, p *theme.Palette) {
			st := &outPanelSt{viewFile: outFile{path: file, add: 2, del: 2, changes: []outChange{{hdcChange: f.changes[0]}, {hdcChange: f.changes[1]}}}}
			a.outRecord(c, p, st, "Saved edits, not full file")
		}, true},
		{"herdr-tool", "Compare " + file, func(a *App, c *ui.Context, p *theme.Palette) {
			a.hdcToolDetail(c, p, &herdr.ToolCall{Name: "Edit", Input: map[string]any{"file_path": file, "old_string": old, "new_string": next}})
		}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			a := New()
			defer a.Close()
			p := theme.Dark()
			// A saved upstream "preview off" preference does not resurrect
			// inline diff code or hide the new compare action.
			a.settingsTree = map[string]any{"ui": map[string]any{"showEditDiffPreview": false}}
			tt := ui.NewTester(func(c *ui.Context) {
				ui.Column(c).Fill().Background(p.Background).Children(func() { ui.Column(c).Width(400).FillHeight().Children(func() { tc.draw(a, c, p) }) })
				a.sideDiffOverlay(c, p)
			}, 1200, 760)
			if tt.HasText("recordBefore =") || tt.HasText("recordAfter =") || tt.HasText("diff preview disabled") {
				t.Fatalf("old inline diff shown in %s: %v", tc.name, tt.Texts())
			}
			artThumbShot(t, tt, "side-diff-entry-"+tc.name)
			sideDiffClick(t, tt, tc.click)
			if a.sideDiff == nil {
				t.Fatalf("%s did not open common viewer", tc.name)
			}
			sideDiffNeed(t, tt, "Before")
			sideDiffNeed(t, tt, "After")
			if !tt.HasText("recordAfter =") {
				t.Fatalf("%s lost the actual change", tc.name)
			}
			if tc.multi {
				sideDiffNeed(t, tt, "Recorded change 1 of 2")
				sideDiffClick(t, tt, "Next recorded change")
				sideDiffNeed(t, tt, "Recorded change 2 of 2")
				if !tt.HasText("recordFinal =") {
					t.Fatal("next recorded edit lost content")
				}
				sideDiffClick(t, tt, "Previous recorded change")
				sideDiffNeed(t, tt, "Recorded change 1 of 2")
			}
			tt.Key(0, ui.KeyEscape)
			tt.Frame()
			if a.sideDiff != nil || tt.HasText("recordBefore =") || tt.HasText("recordAfter =") {
				t.Fatal("closing did not return to concise summary")
			}
		})
	}
}

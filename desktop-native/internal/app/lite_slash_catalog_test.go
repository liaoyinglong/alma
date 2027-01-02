package app

import (
	"encoding/json"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

func liteSlashFixture() []api.SKSkill {
	// Deliberately stale upstream list: all 52 bundled entries claim
	// enabled, including optional defaults. Only seven are offerable.
	rows := []api.SKSkill{}
	for _, n := range append(append([]string{}, liteExcludedSkillNames...), liteOptionalSkillNames...) {
		rows = append(rows, api.SKSkill{ID: "old-" + n, Name: n, Source: "bundled", Enabled: true, Description: "stale catalog fixture"})
	}
	for _, n := range []string{"alma-guide", "programmatic-tools", "references", "system-info", "todo", "web-fetch", "web-search"} {
		rows = append(rows, api.SKSkill{ID: n, Name: n, Source: "bundled", Enabled: true, Description: "Core Alma skill"})
	}
	return rows
}
func TestLiteSlashCatalogAndACP(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	a, ts := liveApp()
	a.cmpInit()
	a.cmp.skillList = liteSlashFixture()
	rows := func() []cmpSlashItem { return a.cmpSlashRefresh("t1", "/skills:").items }
	var names []string
	for _, it := range rows() {
		if it.kind == cmpSlashSkill {
			names = append(names, it.name)
		}
	}
	slices.Sort(names)
	if !slices.Equal(names, []string{"alma-guide", "programmatic-tools", "references", "system-info", "todo", "web-fetch", "web-search"}) {
		t.Fatalf("slash default offerings: %v", names)
	}
	for _, n := range liteExcludedSkillNames {
		if _, ok := a.cmpSkillCommand("t1", "/skills:"+n+" test"); ok {
			t.Fatalf("typed disabled slash loaded %s", n)
		}
		if len(a.cmpSlashSkills("<"+n+">")) != 0 {
			t.Fatalf("old token metadata emitted %s", n)
		}
	}
	stale := cmpSlashItem{kind: cmpSlashSkill, id: "old-voice", name: "voice"}
	if got := a.cmpSlashPickHead("t1", stale, "/skills:voice", func(string) bool { t.Fatal("submitted disabled skill"); return false }); got != "/skills:voice" {
		t.Fatalf("stale selection: %q", got)
	}
	// Explicitly enabling an optional skill and an independent user skill
	// with an excluded name still works.
	for i := range a.cmp.skillList {
		if a.cmp.skillList[i].Name == "scheduler" {
			a.cmp.skillList[i].EnabledExplicit = true
		}
	}
	a.cmp.skillList = append(a.cmp.skillList, api.SKSkill{ID: "mine", Name: "voice", Source: "project", Enabled: true})
	a.cmp.listsAt = time.Now()
	if out, ok := a.cmpSkillCommand("t1", "/skills:voice test"); !ok || out != "<voice> test" {
		t.Fatalf("own same-name skill: %q", out)
	}
	if _, ok := a.cmpSkillCommand("t1", "/scheduler go"); !ok {
		t.Fatal("explicit optional missing")
	}
	// Disable it while the previous row is still in the open picker.
	a.cmpSkillChanged("old-scheduler", &api.SKSkill{ID: "old-scheduler", Name: "scheduler", Source: "bundled", Enabled: false, EnabledExplicit: true})
	if _, ok := a.cmpSkillCommand("t1", "/scheduler go"); ok {
		t.Fatal("old optional selection remained enabled")
	}
	staleOptional := cmpSlashItem{kind: cmpSlashSkill, id: "old-scheduler", name: "scheduler"}
	if got := a.cmpSlashPickHead("t1", staleOptional, "/scheduler", nil); got != "/scheduler" {
		t.Fatalf("disabled cached optional row: %q", got)
	}
	// External ACP command has exactly the same literal slash namespace.
	// It is a separate origin, not a built-in Skill selection.
	ts.data.Model = "fixture:agent"
	a.threads[0].Model = "fixture:agent"
	a.cmp.models = []api.CmpModel{{ProviderID: "fixture", ID: "agent", Name: "Agent", ProviderType: "acp"}}
	a.tk.acp = map[string]*tkACPList{"t1\x00fixture": {cmds: []api.TkACPCommand{{Name: "skills:voice", Description: "Agent-owned command"}}}}
	a.tk.slashGen++
	found := false
	for _, it := range rows() {
		if it.kind == cmpSlashACP && it.label == "/skills:voice" {
			found = true
			if it.source == "" {
				t.Fatal("ACP origin label missing")
			}
			if got, ok := a.tkSlashPick(it, ""); !ok || got != "/skills:voice " {
				t.Fatalf("ACP pick: %q", got)
			}
		}
	}
	if !found {
		t.Fatal("ACP command incorrectly filtered")
	}
	// Skills-first browsing must not shadow an agent-owned exact command.
	exact := a.cmpSlashRefresh("t1", "/skills:voice").items
	if len(exact) < 2 || exact[0].kind != cmpSlashACP || exact[0].label != "/skills:voice" {
		t.Fatalf("exact ACP command should lead: %+v", exact)
	}
	if !slices.ContainsFunc(exact, func(it cmpSlashItem) bool {
		return it.kind == cmpSlashSkill && it.id == "mine" && it.source != ""
	}) {
		t.Fatal("independent project skill missing from exact search")
	}
	if _, ok := a.cmpSkillCommand("t1", "/skills:voice test"); ok {
		t.Fatal("ACP command taken by host skill")
	}
}

func TestLiteSlashPickerNative(t *testing.T) {
	for _, tc := range []struct {
		name, key, shot string
	}{
		{"home", "", "lite-slash-picker.png"},
		{"thread", "t1", "lite-slash-picker-thread.png"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv("ALMA_LITE", "1")
			t.Setenv("ALMA_NATIVE_PREFS", filepath.Join(t.TempDir(), "prefs.json"))
			t.Setenv("ALMA_DATA_DIR", t.TempDir())
			const modelKey = "fixture:model"
			model := api.Model{ProviderID: "fixture", ProviderName: "Fixture", ProviderType: "openai", ID: "model", Name: "Fixture model"}
			cmpModel := api.CmpModel{ProviderID: "fixture", ProviderName: "Fixture", ProviderType: "openai", ID: "model", Name: "Fixture model"}
			skills := liteSlashFixture()
			// The old test started an app with no client or available model:
			// the real composer disables its input in that state. This local
			// fixture models a ready backend and deliberately stale catalog,
			// without starting an actual Alma daemon or provider.
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				switch r.URL.Path {
				case "/api/models":
					_ = json.NewEncoder(w).Encode(map[string]any{"data": []api.CmpModel{cmpModel}})
				case "/api/skills":
					_ = json.NewEncoder(w).Encode(map[string]any{"skills": skills})
				case "/api/threads/t1":
					_ = json.NewEncoder(w).Encode(api.Thread{ID: "t1", Title: "Hello", Model: modelKey})
				default:
					http.NotFound(w, r)
				}
			}))
			defer srv.Close()
			a, ts := liveApp()
			defer a.Close()
			a.nw.scope = &nwScope{}
			a.models = []api.Model{model}
			a.modelsLoaded = true
			a.defaultModel = modelKey
			ts.data.Model, a.threads[0].Model = modelKey, modelKey
			if tc.key == "" {
				a.newChat()
			}
			a.client = api.NewClient(srv.URL)
			a.connected = true
			a.cmpInit()
			a.cmp.models = []api.CmpModel{cmpModel}
			a.cmp.modelsSig = a.cmpModelsSig()
			a.cmp.skillList = skills
			a.cmp.listsWs = a.cmpSkillsWorkspacePath()
			a.cmp.listsAt = time.Now()
			a.cmp.listsBy = map[string]cmpWsSkills{a.cmp.listsWs: {skills: skills, at: a.cmp.listsAt}}
			posts := make(chan func(), 128)
			a.post = func(fn func()) { posts <- fn }
			tt := ui.NewTester(a.View, 1100, 900)
			step := func() {
				for range 8 {
					for {
						select {
						case fn := <-posts:
							fn()
						default:
							goto frame
						}
					}
				frame:
					tt.Advance(50 * time.Millisecond)
					tt.Frame()
				}
			}
			step()
			if !a.threadsReady || a.current != tc.key || a.pickModel() != modelKey || tt.HasText("Starting the Alma server…") {
				t.Fatalf("native composer not ready: current=%q model=%q texts=%v", a.current, a.pickModel(), tt.Texts())
			}
			field, ok := tt.Find(cmpFieldName(tc.key == ""))
			if !ok {
				t.Fatalf("native composer input missing: %v", tt.Texts())
			}
			tt.ClickAt(field.X+field.W/2, field.Y+field.H/2)
			step()
			tt.Type("/skills:")
			step()
			if got := a.draft[tc.key]; got != "/skills:" {
				t.Fatalf("focused native composer did not receive input: %q texts=%v", got, tt.Texts())
			}
			if !tt.HasText("/skills:alma-guide") {
				t.Fatalf("native picker not visible: %v", tt.Texts())
			}
			for _, text := range tt.Texts() {
				for _, name := range liteExcludedSkillNames {
					if strings.Contains(text, "/skills:"+name) {
						t.Fatalf("excluded rendered %s", text)
					}
				}
				for _, name := range liteOptionalSkillNames {
					if strings.Contains(text, "/skills:"+name) {
						t.Fatalf("unselected optional rendered %s", text)
					}
				}
			}
			s := a.cmp.slash
			if s == nil || !s.p.open || len(s.items) != 7 {
				t.Fatalf("native picker expected seven open rows: %#v", s)
			}
			var offered []string
			for _, row := range s.items {
				offered = append(offered, row.name)
			}
			slices.Sort(offered)
			if !slices.Equal(offered, []string{"alma-guide", "programmatic-tools", "references", "system-info", "todo", "web-fetch", "web-search"}) {
				t.Fatalf("native offered rows %v", offered)
			}
			if dir := os.Getenv("ALMA_LITE_UI_SHOTS"); dir != "" {
				tt.SetRendering(true)
				tt.Frame()
				f, err := os.Create(filepath.Join(dir, tc.shot))
				if err != nil {
					t.Fatal(err)
				}
				err = png.Encode(f, tt.Image())
				closeErr := f.Close()
				if err != nil {
					t.Fatal(err)
				}
				if closeErr != nil {
					t.Fatal(closeErr)
				}
				tt.SetRendering(false)
			}
			// The rendered picker is usable, not just present: navigate
			// to its last row, even when it requires scrolling, and select it.
			for i := 0; i < len(s.items) && s.sel != len(s.items)-1; i++ {
				tt.Key(0, ui.KeyDown)
				step()
			}
			if s.sel != len(s.items)-1 || !tt.HasText(s.items[s.sel].label) {
				t.Fatalf("last skill not reachable: selected %d, %v", s.sel, tt.Texts())
			}
			want := "<" + s.items[s.sel].name + "> "
			tt.Key(0, ui.KeyEnter)
			step()
			if got := a.draft[tc.key]; got != want {
				t.Fatalf("native picker selection = %q, want %q", got, want)
			}
		})
	}
}

func TestLiteSlashLabelSourceAndOptionalHint(t *testing.T) {
	a := New()
	defer a.Close()
	const title = "/fixture"
	const origin = "Project skill"
	for _, tc := range []struct {
		name, hint, want string
	}{
		{"source-only", "", ""},
		{"plain-hint", "task", "<task>"},
		{"bracket-hint", "[task]", "[task]"},
		{"angle-hint", "<task>", "<task>"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			tt := ui.NewTester(func(c *ui.Context) {
				a.tkSlashLabel(c, theme.Light(), cmpSlashItem{label: title, source: origin, hint: tc.hint})
			}, 420, 100)
			tt.Frame()
			if !tt.HasText(title) || !tt.HasText(origin) {
				t.Fatalf("missing slash label or source: %v", tt.Texts())
			}
			if tc.want == "" {
				if tt.HasText("<>") {
					t.Fatal("empty hint must not be rendered")
				}
			} else if !tt.HasText(tc.want) {
				t.Fatalf("missing hint %q: %v", tc.want, tt.Texts())
			}
		})
	}
}

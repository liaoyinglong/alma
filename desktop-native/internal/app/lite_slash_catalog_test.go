package app

import (
	"image/png"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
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
		if _, _, _, ok := a.cmpSkillCommand("t1", "/skills:"+n+" test"); ok {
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
	if out, sel, _, ok := a.cmpSkillCommand("t1", "/skills:voice test"); !ok || out != "<voice> test" || !slices.Contains(sel.ids, "mine") {
		t.Fatalf("own same-name skill: %q %+v", out, sel)
	}
	if _, _, _, ok := a.cmpSkillCommand("t1", "/scheduler go"); !ok {
		t.Fatal("explicit optional missing")
	}
	// Disable it while the previous row is still in the open picker.
	a.cmpSkillChanged("old-scheduler", &api.SKSkill{ID: "old-scheduler", Name: "scheduler", Source: "bundled", Enabled: false, EnabledExplicit: true})
	if _, _, _, ok := a.cmpSkillCommand("t1", "/scheduler go"); ok {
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
	if _, _, _, ok := a.cmpSkillCommand("t1", "/skills:voice test"); ok {
		t.Fatal("ACP command taken by host skill")
	}
}

func TestLiteSlashPickerNative(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	a := New()
	defer a.Close()
	a.cmpInit()
	a.cmp.skillList = liteSlashFixture()
	a.cmp.listsAt = time.Now()
	a.newChat()
	tt := ui.NewTester(a.View, 1100, 900)
	step := func() {
		for range 8 {
			tt.Advance(50 * time.Millisecond)
			tt.Frame()
		}
	}
	step()
	tt.Type("/skills:")
	step()
	if !tt.HasText("/skills:alma-guide") {
		t.Fatalf("native picker not open: %v", tt.Texts())
	}
	for _, text := range tt.Texts() {
		for _, name := range liteExcludedSkillNames {
			if strings.Contains(text, "/skills:"+name) {
				t.Fatalf("excluded rendered %s", text)
			}
		}
	}
	if s := a.cmp.slash; s == nil || len(s.items) != 7 {
		t.Fatalf("native picker expected seven rows: %#v", s)
	}
	if dir := os.Getenv("ALMA_LITE_UI_SHOTS"); dir != "" {
		tt.SetRendering(true)
		tt.Frame()
		f, err := os.Create(filepath.Join(dir, "lite-slash-picker.png"))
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
	}
}

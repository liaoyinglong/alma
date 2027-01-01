package skills

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/yetone/alma/server-go/internal/jsonx"
	"github.com/yetone/alma/server-go/internal/routetest"
)

func TestLiteManagedSkillCatalog(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	e := setup(t)
	t.Setenv("CLAUDE_CONFIG_DIR", filepath.Join(e.home, ".claude"))
	t.Setenv("CODEX_HOME", filepath.Join(e.home, ".codex"))
	full, err := filepath.Abs(filepath.Join("..", "..", "..", "electron", "skills", "bundled"))
	if err != nil {
		t.Fatal(err)
	}
	e.br.bundled = full
	load := func() map[string]*jsonx.Object {
		obj := routetest.Obj(t, e.reg, "GET", "/api/skills", "", 200)
		rows := map[string]*jsonx.Object{}
		for _, v := range obj.Val("skills").([]any) {
			sk, _ := jsonx.AsObject(v)
			name, _ := sk.Val("name").(string)
			rows[name] = sk
		}
		return rows
	}
	initial := load()
	if len(initial) != 13 {
		t.Fatalf("installed %d want 13", len(initial))
	}
	if initial["inbox"] != nil {
		t.Fatal("mixed Full Inbox skill must stay excluded; ordinary chat Inbox is a client surface")
	}
	if chrome := initial["chrome-relay"]; chrome == nil || chrome.Val("source") != "bundled" || chrome.Val("enabled") != true || initial["browser"] != nil {
		t.Fatal("the dedicated Chrome Relay skill must be installed and enabled; the mixed browser skill must remain excluded")
	}
	var offered []string
	for n, sk := range initial {
		if sk.Val("enabled") == true {
			offered = append(offered, n)
		}
	}
	slices.Sort(offered)
	if !slices.Equal(offered, []string{"alma-guide", "chrome-relay", "programmatic-tools", "references", "system-info", "todo", "web-fetch", "web-search"}) {
		t.Fatalf("defaults %v", offered)
	}
	if initial["scheduler"].Val("enabledExplicit") != false {
		t.Fatal("default optional marked explicit")
	}

	// old Alma-managed exports, the same source/path pattern as the
	// real issue. Keep their files, but do not reimport them.
	lead := write(t, filepath.Join(e.home, ".claude", "skills"), "alma-lead", md("lead", "old export", "", AgentMarker+"\nLEAD FIXTURE"))
	memory := write(t, filepath.Join(e.home, ".agents", "skills"), "memory-management", md("memory-management", "old export", "", AgentMarker+"\nMEMORY FIXTURE"))
	raw, err := os.ReadFile(filepath.Join(full, "voice", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	voice := write(t, e.personal(), "voice", string(raw))
	user := write(t, filepath.Join(e.home, ".codex", "skills"), "reactions", md("reactions", "mine", "", "USER REACTIONS"))
	// Former enabled DB state is not a license to reimport an excluded copy.
	for _, d := range []string{lead, memory, voice} {
		if err := saveState(t.Context(), e.db, skillID(d), d, true, 0, "2026-12-30T12:00:00Z"); err != nil {
			t.Fatal(err)
		}
	}
	e.svc.CleanupLegacyBundled(full)
	e.svc.loadedAt = time.Time{}
	got := load()
	for _, n := range []string{"lead", "memory-management", "voice"} {
		if got[n] != nil {
			t.Errorf("managed copy reimported: %s", n)
		}
	}
	if got["reactions"] == nil || got["reactions"].Val("source") != "codex" {
		t.Fatal("independent same-name skill missing")
	}
	for _, folder := range []string{lead, memory, voice, user} {
		if _, err := os.Stat(filepath.Join(folder, "SKILL.md")); err != nil {
			t.Fatalf("files not preserved: %v", err)
		}
	}
	for _, folder := range []string{lead, memory, voice} {
		routetest.Want(t, e.reg, "GET", "/api/skills/"+skillID(folder), "", 404)
	}
	scheduler := got["scheduler"]
	sid, _ := scheduler.Val("id").(string)
	updated := routetest.Obj(t, e.reg, "PUT", "/api/skills/"+sid, `{"enabled":true}`, 200)
	if updated.Val("enabled") != true || updated.Val("enabledExplicit") != true {
		t.Fatalf("explicit enable: %s", jsonx.Marshal(updated))
	}
	e.svc.loadedAt = time.Time{}
	if load()["scheduler"].Val("enabledExplicit") != true {
		t.Fatal("saved explicit choice lost")
	}
}

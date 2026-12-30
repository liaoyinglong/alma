package skills

import (
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/yetone/alma/server-go/internal/jsonx"
	"github.com/yetone/alma/server-go/internal/routetest"
)

func TestLiteSkillCatalogAndAlwaysInject(t *testing.T) {
	e := setup(t)
	if _, err := e.db.Exec(turnSchema); err != nil {
		t.Fatal(err)
	}
	image := write(t, e.bundled, "image-gen", md("image-gen", "Built-in image generation", "always-inject: true\nallowed-tools:\n  - ImageGenFixture\n", "BUNDLED IMAGE"))
	browser := write(t, e.bundled, "browser", md("browser", "Built-in browser", "", "BUNDLED BROWSER"))
	user := write(t, e.personal(), "browser", md("browser", "User browser", "allowed-tools:\n  - WebFetch\n", "USER BROWSER"))
	write(t, e.bundled, "programmatic-tools", md("programmatic-tools", "PTC", "always-inject: true\nallowed-tools:\n  - PTCFixture\n", "PTC"))
	write(t, e.bundled, "scheduler", md("scheduler", "optional schedule", "allowed-tools:\n  - ScheduleFixture\n", "SCHEDULE"))
	write(t, e.bundled, "web-fetch", md("web-fetch", "ordinary web fetch", "", "FETCH"))
	workspace := filepath.Join(t.TempDir(), "project")
	project := write(t, filepath.Join(workspace, ".alma", "skills"), "plan-mode", md("plan-mode", "Project planner", "", "PROJECT PLAN"))
	write(t, e.bundled, "plan-mode", md("plan-mode", "Bundled planner", "", "BUNDLED PLAN"))
	imageID := skillID(image)
	userID := skillID(user)
	path := "/api/skills?workspacePath=" + url.QueryEscape(workspace)
	load := func() map[string]*jsonx.Object {
		v := routetest.Obj(t, e.reg, "GET", path, "", 200)
		out := map[string]*jsonx.Object{}
		for _, row := range v.Val("skills").([]any) {
			o, _ := jsonx.AsObject(row)
			n, _ := o.Val("name").(string)
			out[n] = o
		}
		return out
	}
	t.Setenv("ALMA_LITE", "0")
	full := load()
	if full["image-gen"] == nil || full["browser"].Val("source") != "bundled" {
		t.Fatalf("full catalog: %+v", full)
	}
	// Simulated saved selection: the bundled image is always injected in Full.
	makeReq := func(catalog map[string]*jsonx.Object) TurnRequest {
		req := TurnRequest{ThreadID: "t1", HasThread: true, Auto: true, WorkspacePath: workspace, DefaultSkillSelection: "auto"}
		for _, o := range catalog {
			id, _ := o.Val("id").(string)
			if o.Val("enabled") == true {
				req.EnabledIDs = append(req.EnabledIDs, id)
			}
		}
		req.AnalysisSkillIDs = []any{imageID, userID}
		return req
	}
	f, err := runTurn(t, e, makeReq(full))
	if err != nil || !slices.Contains(f.AlwaysInject, "image-gen") || !slices.Contains(f.RequiredTools, "ImageGenFixture") {
		t.Fatalf("full always: %+v %v", f, err)
	}
	t.Setenv("ALMA_LITE", "1")
	routetest.Want(t, e.reg, "GET", "/api/skills/"+imageID, "", 404)
	lite := load()
	if lite["scheduler"].Val("enabled") != false {
		t.Fatal("optional default not disabled")
	}
	if lite["image-gen"] != nil || lite["browser"].Val("source") != "personal" || lite["plan-mode"].Val("source") != "project" || lite["web-fetch"] == nil {
		t.Fatalf("lite catalog: %v", lite)
	}
	routetest.Want(t, e.reg, "GET", "/api/skills/"+imageID, "", 404)
	r, err := runTurn(t, e, makeReq(lite))
	if err != nil {
		t.Fatal(err)
	}
	if slices.Contains(r.SkillIDs, imageID) || slices.Contains(r.AlwaysInject, "image-gen") || strings.Contains(r.Prompt+r.Picked, "image-gen") || slices.Contains(r.RequiredTools, "ImageGenFixture") {
		t.Fatalf("removed skill leaked: %+v", r)
	}
	if !slices.Contains(r.SkillIDs, userID) || !slices.Contains(r.RequiredTools, "WebFetch") {
		t.Fatalf("lost user skill: %+v", r)
	}
	req := makeReq(lite)
	req.Auto = false
	req.ThreadSkillIDs = []any{imageID, userID}
	r, err = runTurn(t, e, req)
	if err != nil || slices.Contains(r.SkillIDs, imageID) || slices.Contains(r.RequiredTools, "ImageGenFixture") {
		t.Fatalf("stale explicit selection: %+v %v", r, err)
	}
	req = makeReq(lite)
	req.Auto = true
	req.ACP = true
	req.AnalysisSkillIDs = append(req.AnalysisSkillIDs, lite["scheduler"].Val("id"))
	r, err = runTurn(t, e, req)
	if err != nil || strings.Contains(r.Prompt+r.Picked, "scheduler") || slices.Contains(r.RequiredTools, "ScheduleFixture") {
		t.Fatalf("optional leaked: %+v %v", r, err)
	}
	if strings.Contains(r.Prompt+r.Picked, "programmatic-tools") || slices.Contains(r.RequiredTools, "PTCFixture") {
		t.Fatalf("external ACP got PTC: %+v", r)
	}
	if !strings.Contains(r.Prompt, "Root (bundled):") || !strings.Contains(r.Picked, "Root (personal):") {
		t.Fatalf("missing exact roots: %+v", r)
	}
	// An explicit write persists independently of the default.
	id, _ := lite["scheduler"].Val("id").(string)
	folder, _ := lite["scheduler"].Val("path").(string)
	if err := saveState(t.Context(), e.db, id, folder, true, 0, "2026-12-30T12:00:00Z"); err != nil {
		t.Fatal(err)
	}
	e.svc.loadedAt = time.Time{}
	lite = load()
	if lite["scheduler"].Val("enabled") != true {
		t.Fatal("explicit enable lost")
	}
	// No source file or saved setting is deleted. Loading Full again restores
	// the bundled inventory (cache keys include the profile).
	for _, p := range []string{image, browser, user, project} {
		if _, err := os.Stat(filepath.Join(p, "SKILL.md")); err != nil {
			t.Fatalf("lost skill %s: %v", p, err)
		}
	}
	t.Setenv("ALMA_LITE", "0")
	if load()["image-gen"] == nil {
		t.Fatal("full comparison did not restore")
	}
}

package turnprep

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/yetone/alma/server-go/internal/jsonx"
	"github.com/yetone/alma/server-go/internal/turntools"
)

// Count the actual bundled assets fed through the native turn inventory,
// with everything enabled as a controlled comparator. No model/provider.
// User-owned/project skills (including matching names) are not counted or
// disabled by the product profile.
func TestLiteBundledSkillInventory(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("..", "..", "..", "electron", "skills", "bundled", "*", "SKILL.md"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) == 0 {
		t.Fatal("bundled inventory missing")
	}
	var rows []map[string]any
	var ids []string
	for _, p := range paths {
		b, err := os.ReadFile(p)
		if err != nil {
			t.Fatal(err)
		}
		parts := strings.SplitN(string(b), "---", 3)
		if len(parts) < 3 {
			t.Fatalf("missing frontmatter %s", p)
		}
		var name string
		for _, line := range strings.Split(parts[1], "\n") {
			if strings.HasPrefix(line, "name:") {
				name = strings.Trim(strings.TrimSpace(strings.TrimPrefix(line, "name:")), "\"'")
				break
			}
		}
		if name == "" {
			t.Fatalf("missing skill name: %s", p)
		}
		ids = append(ids, name)
		rows = append(rows, map[string]any{"id": name, "name": name, "path": filepath.Dir(p), "source": "bundled", "enabled": true})
	}
	b, _ := json.Marshal(rows)
	sorted := skillsObjs(t, string(b))
	req := jsonx.NewObject()
	idList := make([]any, len(ids))
	for i, id := range ids {
		idList[i] = id
	}
	req.Set("enabledIds", idList)
	req.Set("unofferedIds", []any{})
	t.Setenv("ALMA_LITE", "0")
	full, why := NativeSkills(sorted, req, nil, "", nil)
	if why != "" {
		t.Fatal(why)
	}
	t.Setenv("ALMA_LITE", "1")
	lite, why := NativeSkills(sorted, req, nil, "", nil)
	if why != "" {
		t.Fatal(why)
	}
	var removed []string
	for _, name := range full.Available {
		if !slices.Contains(lite.Available, name) {
			removed = append(removed, name)
		}
	}
	slices.Sort(removed)
	want := []string{"alchemy", "artifact-sidebar", "board", "bots", "browser", "computer-use", "daily-report", "discord", "file-manager", "google-drive", "herdr", "image-gen", "inbox", "lead", "legion", "memory-management", "music-gen", "music-listener", "notebook", "personal-agent", "plan-mode", "plan-weave", "plugin-creator", "poppy", "reactions", "relay-setup", "self-management", "self-reflection", "selfie", "send-file", "skill-hub", "skill-search", "team", "telegram", "theme-creator", "thread-management", "travel", "twitter-cli", "twitter-media", "voice", "xiaohongshu-cli"}
	if slices.Contains(full.Available, "chrome-relay") || !slices.Contains(lite.Available, "chrome-relay") {
		t.Fatal("Chrome-specific skill is Lite-only")
	}
	if !slices.Equal(removed, want) {
		t.Fatalf("unexpected product skill delta: %v want %v", removed, want)
	}
	for _, name := range []string{"alma-guide", "references", "web-search", "web-fetch", "todo", "system-info", "programmatic-tools"} {
		if !slices.Contains(lite.Available, name) {
			t.Fatalf("missing ordinary chat skill %s", name)
		}
	}
	t.Logf("bundled discovery candidate count: %d -> %d (%d excluded)", len(full.Available), len(lite.Available), len(removed))
	t.Logf("excluded: %v", removed)
}

// Catalog size is not the number exposed to a real model. Here, compare
// the same deterministic explicit-tool selection on both profiles and
// ensure the ordinary file/chat/approval tool set has not been lost.
func TestLiteCoreToolSet(t *testing.T) {
	chosen := []string{"Bash", "Read", "Write", "Edit", "Glob", "Grep", "Skill", "WebFetch", "WebSearch", "AskUserQuestion"}
	var beforeCatalog, beforeGated, beforeActive []string
	for _, mode := range []string{"0", "1"} {
		t.Setenv("ALMA_LITE", mode)
		catalog := turntools.BuiltinNames()
		gated, active := turntools.GateChosenTools(catalog, chosen, chosen, nil, false)
		t.Logf("profile %s: %d catalog entries, %d gated, %d model-active in explicit fixture", mode, len(catalog), len(gated), len(active))
		for _, name := range chosen {
			if !slices.Contains(active, name) {
				t.Fatalf("missing chosen ordinary tool %s", name)
			}
		}
		// Ten standalone PPT tools are Full-only, in addition to the
		// 11 in-app Browser tools; ChromeRelay tools are shared. The explicitly chosen normal tools and
		// existing chart/widget delta must not change.
		for _, name := range []string{"PresentationCreate", "PresentationUpsertSlide", "PresentationValidate", "PresentationRender", "PresentationReview", "PresentationInspectTemplate", "PresentationExtractMaterial", "PresentationListDesigns", "PresentationListIcons", "PresentationListLayouts"} {
			if slices.Contains(catalog, name) != (mode == "0") {
				t.Fatalf("profile %s: incorrect PPT catalog membership: %s", mode, name)
			}
		}
		if mode == "0" {
			beforeCatalog = catalog
			beforeGated = gated
			beforeActive = active
		} else if len(beforeCatalog)-len(catalog) != 21 || len(beforeGated)-len(gated) != 4 || len(beforeActive)-len(active) != 4 {
			t.Fatal("ordinary selected tool set differs")
		}
	}
}

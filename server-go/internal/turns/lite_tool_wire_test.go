package turns

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/yetone/alma/server-go/ai/jsjson"
	"github.com/yetone/alma/server-go/internal/nodebridge"

	"github.com/yetone/alma/server-go/internal/turnprep"
	"github.com/yetone/alma/server-go/internal/turntools"
)

// Capture the emitted OpenAI-compatible HTTP request on loopback. The
// runner, provider adapter, profile, schema definitions and active-set code
// are real. Selections, a one-tool MCP and SSE response are fixtures.
func TestLiteToolWire(t *testing.T) {
	const mock = "fixture__echo"
	core := []string{"Bash", "Read", "Write", "Edit", "Glob", "Grep", "Skill", "WebFetch", "WebSearch", "AskUserQuestion"}
	for _, mode := range []string{"0", "1"} {
		t.Setenv("ALMA_LITE", mode)
		lite := mode == "1"
		builtins := turntools.BuiltinNames()
		for _, tc := range []struct {
			name               string
			selected           []string
			choose, ptc, plain bool
		}{
			{"plain", nil, false, false, true},
			{"auto", nil, false, false, false},
			{"auto-skill", []string{"Skill", "Bash"}, false, false, false},
			{"auto-ptc", nil, false, true, false},
			{"auto-mcp", []string{mock}, false, false, false},
			{"all", turnprep.AllBuiltInToolKeys, true, false, false},
			{"core", core, true, false, false},
			{"chosen-optional", []string{"pieChart", "PresentationCreate", mock}, true, false, false},
		} {
			catalog := append(append([]string{}, builtins...), mock)
			if tc.ptc {
				catalog = append(catalog, "run_script")
			}
			avail := map[string]bool{}
			for _, n := range catalog {
				avail[n] = true
			}
			active := turntools.BuildInitialActiveTools(tc.selected, avail, tc.ptc, false)
			if tc.choose {
				catalog, active = turntools.GateChosenTools(catalog, active, tc.selected, nil, false)
			}
			if tc.plain {
				catalog = nil
				active = nil
			}
			defs := []any{}
			for _, n := range catalog {
				switch n {
				case mock:
					defs = append(defs, map[string]any{"name": n, "type": "function", "description": "Echo fixture text", "inputSchema": map[string]any{"type": "object", "properties": map[string]any{"text": map[string]any{"type": "string"}}}})
				case "run_script":
					d, ok := turntools.RunScriptDef(catalog[:len(catalog)-1])
					if !ok {
						t.Fatal("PTC schema unavailable")
					}
					defs = append(defs, d)
				default:
					defs = append(defs, map[string]any{"name": n, "builtin": n})
				}
			}
			l := &llm{script: []func(http.ResponseWriter, http.Flusher){sse(chunk(`{"role":"assistant","content":"ok"}`, ""), chunk(`{}`, "stop"))}}
			_, fin := startTurn(t, l, newFakeBridge(), &fakeThreads{}, func(p map[string]any) { p["tools"] = defs; p["initialActiveTools"] = active })
			if fin.Error != nil || fin.Outcome == nil {
				t.Fatal(tc.name, fin.Error)
			}
			var req struct{ Tools json.RawMessage }
			if err := json.Unmarshal([]byte(l.bodies[0]), &req); err != nil {
				t.Fatal(err)
			}
			var wire []struct{ Function struct{ Name string } }
			if len(req.Tools) > 0 {
				if err := json.Unmarshal(req.Tools, &wire); err != nil {
					t.Fatal(err)
				}
			}
			var names []string
			for _, x := range wire {
				names = append(names, x.Function.Name)
			}
			for _, n := range active {
				if avail[n] && !slices.Contains(names, n) {
					t.Fatal("active schema missing", mode, tc.name, n, names)
				}
			}
			if tc.name == "plain" && len(names) != 0 || tc.name == "auto" && ((lite && len(names) != 2) || (!lite && len(names) != 6)) {
				t.Fatal(mode, tc.name, names)
			}
			if lite && tc.name != "chosen-optional" && (slices.Contains(names, "barChart") || slices.Contains(names, "PresentationCreate")) {
				t.Fatal("unrequested optional schema", names)
			}
			if tc.name == "chosen-optional" && (!slices.Contains(names, "pieChart") || slices.Contains(names, "PresentationCreate") == lite || !slices.Contains(names, mock)) {
				t.Fatal(names)
			}
			if tc.name == "auto-mcp" && !slices.Contains(names, mock) {
				t.Fatal(names)
			}
			t.Logf("WIRE %s %s | %d | %d | %s", mode, tc.name, len(names), utf8.RuneCount(req.Tools), strings.Join(names, ","))
		}
	}
}
func TestLiteToolDiscoveryOffline(t *testing.T) {
	t.Setenv("ALMA_LITE", "1")
	env := &toolSearchEnv{ts: &nodebridge.TurnNativeToolSearch{Builtin: []string{"Read", "pieChart", "PresentationCreate", "ChromeRelayListTabs", "BrowserOpen"}}, model: func() (any, error) { t.Fatal("local match attempted a secondary model"); return nil, nil }}
	for query, want := range map[string]string{"图表": "pieChart", "files": "Read", "浏览器": "ChromeRelayListTabs"} {
		o, err := toolSearchRun(context.Background(), env, jsjson.Obj("query", query, "type", "builtin", "limit", float64(1)))
		if err != nil || !strings.Contains(jsjson.MarshalString(o), `"id":"`+want+`"`) {
			t.Fatal(query, o, err)
		}
	}
	for _, query := range []string{"BrowserOpen", "PresentationCreate", "slides"} {
		if got := liteBuiltinMatches(query, env.ts.Builtin, 20); len(got) > 0 {
			t.Fatal(query, got)
		}
	}
}

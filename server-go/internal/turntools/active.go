package turntools

import "github.com/yetone/alma/server-go/internal/liteprofile"

// active.go holds electron/tools/activeToolSet.ts's tables and
// turn-tool-gate.ts gateChosenTools (turnkeys and turnprep both read them).
//
// gateChosenTools: turn-tool-gate.ts gateChosenTools: a chat that picked its
// tools by hand gets those tools and nothing more — the picked tools, the
// always-on display tools, the turn's skills' tools and, in artifact mode,
// the artifact tools (each with its companions), never ToolSearch.

// Always-on tools (electron/tools/activeToolSet.ts).
var (
	AlwaysActive         = []string{"ToolSearch", "AskUserQuestion", "widgetReadme", "widgetRenderer", "pieChart", "barChart"}
	HeadlessAlwaysActive = []string{"ToolSearch"}
	PTCActive            = []string{"run_script", "Task", "TaskOutput"}
	// Companions is TOOL_COMPANIONS, in its order.
	Companions = []struct {
		Parent string
		With   []string
	}{{"Bash", []string{"BashOutput", "KillShell"}}, {"Task", []string{"TaskOutput"}}}
)

// DefaultActive keeps optional chart/widget schemas searchable without sending
// them on every Lite turn. A hand-picked tool is still honored.
func DefaultActive() []string {
	if liteprofile.Enabled() {
		return []string{"ToolSearch", "AskUserQuestion"}
	}
	return AlwaysActive
}

// artifactTools is turn-tool-gate.ts ARTIFACT_TOOLS.
var artifactTools = []string{"Write", "Edit", "Read", "Glob", "Bash", "Skill"}

// GateChosenTools is gateChosenTools over the catalog's names (in order):
// the gated catalog and the active list Node hands the model.
func GateChosenTools(catalog, active, toolKeys, skillRequired []string, artifacts bool) (gated, activeOut []string) {
	want := newNameSet()
	for _, group := range [][]string{toolKeys, skillRequired, DefaultActive()} {
		for _, k := range group {
			want.add(k)
		}
	}
	if artifacts {
		for _, k := range artifactTools {
			want.add(k)
		}
	}
	available := map[string]bool{}
	for _, n := range catalog {
		available[n] = true
	}
	// want.delete('ToolSearch'), then expandActiveToolCompanions.
	allow := newNameSet()
	for _, k := range want.list {
		if k != "ToolSearch" {
			allow.add(k)
		}
	}
	for _, c := range Companions {
		if !allow.has[c.Parent] {
			continue
		}
		for _, k := range c.With {
			if available[k] {
				allow.add(k)
			}
		}
	}
	in := map[string]bool{}
	gated = []string{}
	for _, n := range catalog {
		if allow.has[n] && !in[n] {
			in[n] = true
			gated = append(gated, n)
		}
	}
	out := newNameSet()
	for _, n := range active {
		if in[n] {
			out.add(n)
		}
	}
	for _, n := range allow.list {
		if in[n] {
			out.add(n)
		}
	}
	return gated, append([]string{}, out.list...)
}

// nameSet is a JS Set of strings.
type nameSet struct {
	list []string
	has  map[string]bool
}

func newNameSet() *nameSet { return &nameSet{has: map[string]bool{}} }

func (o *nameSet) add(s string) {
	if !o.has[s] {
		o.has[s] = true
		o.list = append(o.list, s)
	}
}

// BuildInitialActiveTools is buildInitialActiveTools.
func BuildInitialActiveTools(effective []string, available map[string]bool, ptc, headless bool) []string {
	set := newNameSet()
	for _, k := range effective {
		set.add(k)
	}
	always := DefaultActive()
	if headless {
		always = HeadlessAlwaysActive
	}
	for _, k := range always {
		set.add(k)
	}
	if !liteprofile.Enabled() && ptc && available["run_script"] {
		for _, k := range PTCActive {
			if available[k] {
				set.add(k)
			}
		}
	}
	for _, c := range Companions {
		if !set.has[c.Parent] {
			continue
		}
		for _, k := range c.With {
			if available[k] {
				set.add(k)
			}
		}
	}
	return set.list
}

// Package liteprofile defines the fork's reversible, non-persistent runtime profile.
package liteprofile

import (
	_ "embed"
	"encoding/json"
	"strings"
)

//go:embed excluded-skills.json
var excludedJSON []byte

var excluded = func() map[string]bool {
	var names []string
	if err := json.Unmarshal(excludedJSON, &names); err != nil {
		panic(err)
	}
	set := make(map[string]bool, len(names))
	for _, name := range names {
		set[name] = true
	}
	return set
}()

//go:embed lite-only-skills.json
var liteOnlyJSON []byte

var liteOnly = func() map[string]bool {
	var names []string
	if err := json.Unmarshal(liteOnlyJSON, &names); err != nil {
		panic(err)
	}
	set := make(map[string]bool, len(names))
	for _, name := range names {
		set[name] = true
	}
	return set
}()

// BundledSkillAllowed does not withhold user/project-defined skills with the same name.
func BundledSkillAllowed(name, source string) bool {
	if source != "bundled" {
		return true
	}
	name = strings.ToLower(strings.TrimSpace(name))
	if Enabled() {
		return !excluded[name]
	}
	return !liteOnly[name]
}

// CollaborationPath matches public Team/People REST and Team websocket paths only.
// Compare whole segments like the case-insensitive HTTP router; never intercept
// paired devices, mobile Relay, ordinary threads, MCP clients or ACP.
func CollaborationPath(path string) bool {
	if !Enabled() {
		return false
	}
	path = strings.ToLower(path)
	for _, base := range []string{"/api/team", "/api/people", "/ws/team"} {
		if path == base || strings.HasPrefix(path, base+"/") {
			return true
		}
	}
	return false
}

// VoicePath blocks active voice operations, including sending new voice notes.
// Historical audio downloads and generic attachment handling remain intact.
func VoicePath(path string) bool {
	if !Enabled() {
		return false
	}
	path = strings.TrimSuffix(strings.ToLower(path), "/")
	for _, base := range []string{"/api/tts", "/api/whisper", "/api/speech", "/api/dictation", "/api/voice", "/api/voice-notes"} {
		if path == base || strings.HasPrefix(path, base+"/") {
			return true
		}
	}
	p := strings.Split(path, "/")
	return len(p) == 5 && p[0] == "" && p[1] == "api" && (p[2] == "chat" || p[2] == "threads") && p[3] != "" && p[4] == "send-voice"
}

// ChannelPath is scoped to external bot channels, not ordinary chat,
// generic attachments, native ACP, settings or device Relay.
func ChannelPath(path string) bool {
	if !Enabled() {
		return false
	}
	path = strings.TrimSuffix(strings.ToLower(path), "/")
	for _, base := range []string{"/api/channels", "/api/telegram", "/api/discord", "/api/feishu", "/api/lark", "/api/weixin", "/api/raft", "/api/dingtalk", "/api/plugin-channels"} {
		if path == base || strings.HasPrefix(path, base+"/") {
			return true
		}
	}
	switch path {
	case "/api/settings/test-telegram", "/api/settings/detect-telegram-users", "/api/settings/test-dingtalk":
		return true
	}
	p := strings.Split(path, "/")
	if len(p) == 5 && p[1] == "api" && p[2] == "bots" && p[3] != "" && p[4] == "channels" {
		return true
	}
	if len(p) != 5 || p[1] != "api" || p[2] != "chat" || p[3] == "" {
		return false
	}
	switch p[4] {
	case "send-audio", "send-document", "send-photo", "send-text", "send-video", "send-voice":
		return true
	}
	return false
}

// PersonalPath does not intercept ordinary threads, tools, cron, webhooks
// that target a thread, ACP or the mobile Relay gateway.
func PersonalPath(path string) bool {
	if !Enabled() {
		return false
	}
	path = strings.ToLower(path)
	for _, base := range []string{"/api/personal", "/api/bots", "/api/rooms", "/api/groups/bots", "/api/groups/targets"} {
		if path == base || strings.HasPrefix(path, base+"/") {
			return true
		}
	}
	return false
}

// HerdrPath removes the coding-agent surface, not the shared transport or
// historical attachments. Keep /api/herdr-remote and /api/alma-remote,
// health, screen/Chrome and the remembered-computer discovery API.
func HerdrPath(path string) bool {
	if !Enabled() {
		return false
	}
	path = strings.ToLower(path)
	if path == "/ws/herdr" || strings.HasPrefix(path, "/ws/herdr/") {
		return true
	}
	if path != "/api/herdr" && !strings.HasPrefix(path, "/api/herdr/") {
		return false
	}
	for _, name := range []string{"info", "sysinfo", "computers", "file", "image", "sent", "upload", "dirs", "put", "open-url"} {
		base := "/api/herdr/" + name
		if path == base || strings.HasPrefix(path, base+"/") {
			return false
		}
	}
	return true
}

// MemoryActivityPath fences crystallization, built-in long-term memory and screen recording.
// Ordinary conversation history, references to past messages, MCP clients,
// the display/remote helpers and notification activity remain available.
func MemoryActivityPath(path string) bool {
	if !Enabled() {
		return false
	}
	path = strings.ToLower(path)
	for _, base := range []string{"/api/crystal", "/__alma_go/crystal-node", "/api/memories", "/api/activity-recorder", "/api/tool-model/memory", "/ws/memory", "/__alma_go/activity", "/__alma_go/activity-node"} {
		if path == base || strings.HasPrefix(path, base+"/") {
			return true
		}
	}
	return false
}

// CrystalRefHidden only filters runtime discovery/context; it never alters persisted references.
func CrystalRefHidden(kind string) bool { return (kind == "crystal" || kind == "bundle") && Enabled() }

// ManagedComputerUse selects Alma's shipped stdio script, not the friendly
// server name. Old managed records stay on disk when switching profiles.
func ManagedComputerUse(command, args any) bool {
	if !Enabled() {
		return false
	}
	if _, ok := command.(string); !ok {
		return false
	}
	match := func(arg string) bool {
		p := strings.ReplaceAll(arg, "\\", "/")
		return p == "alma-computer-use-mcp.mjs" || strings.HasSuffix(p, "/alma-computer-use-mcp.mjs")
	}
	switch a := args.(type) {
	case []any:
		for _, x := range a {
			if s, ok := x.(string); ok && match(s) {
				return true
			}
		}
	case []string:
		for _, s := range a {
			if match(s) {
				return true
			}
		}
	}
	return false
}

func ComputerUsePath(path string) bool {
	if !Enabled() {
		return false
	}
	path = strings.ToLower(path)
	for _, p := range []string{"/api/computer-use", "/api/pip/computer-use-activity"} {
		if path == p || strings.HasPrefix(path, p+"/") {
			return true
		}
	}
	return false
}

// PackagingFeaturePath disables optional physical runtimes before routing/waking Node.
func PackagingFeaturePath(path string) bool {
	if !Enabled() {
		return false
	}
	p := strings.ToLower(path)
	for _, base := range []string{"/api/local-embeddings", "/api/presentations", "/__alma_go/local-embeddings"} {
		if p == base || strings.HasPrefix(p, base+"/") {
			return true
		}
	}
	return false
}

func DisabledBuiltin(name string) bool {
	return BrowserBuiltin(name) || (Enabled() && strings.HasPrefix(name, "Presentation"))
}

// BrowserBuiltin applies only to the built-in registry, not external tools.
func BrowserBuiltin(name string) bool {
	return Enabled() && strings.HasPrefix(name, "Browser")
}

func BrowserPath(path string) bool {
	if !Enabled() {
		return false
	}
	p := strings.ToLower(path)
	if op, ok := strings.CutPrefix(p, "/api/iab/"); ok {
		op, _, _ = strings.Cut(op, "/")
		switch op {
		case "click", "type", "eval", "locator", "cdp", "cua", "dom-click", "dom-type", "get-visible-dom", "read-dom", "clipboard", "upload":
			return true
		}
	}
	return false
}

//go:embed optional-skills.json
var optionalJSON []byte

var optional = func() map[string]bool {
	var names []string
	if err := json.Unmarshal(optionalJSON, &names); err != nil {
		panic(err)
	}
	out := map[string]bool{}
	for _, n := range names {
		out[n] = true
	}
	return out
}()

// On a fresh profile, optional skills remain installed but opt-in.
// Explicit saved preferences, including Full's old preferences, take precedence.
func SkillDefaultEnabled(name, source string) bool {
	return !Enabled() || source != "bundled" || !optional[strings.ToLower(strings.TrimSpace(name))]
}

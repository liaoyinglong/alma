// Package liteprofile defines the fork's reversible, non-persistent runtime profile.
package liteprofile

import (
	"os"
	"strings"
)

// Enabled is on by default. ALMA_LITE=0 restores upstream behavior for comparison.
func Enabled() bool { return os.Getenv("ALMA_LITE") != "0" }

var excluded = map[string]bool{
	"board": true, "bots": true, "discord": true, "herdr": true, "legion": true,
	"memory-management": true, "personal-agent": true, "self-management": true,
	"self-reflection": true, "selfie": true, "team": true, "telegram": true,
	"travel": true, "voice": true,
}

// BundledSkillAllowed does not withhold user/project-defined skills with the same name.
func BundledSkillAllowed(name, source string) bool {
	return !Enabled() || source != "bundled" || !excluded[strings.ToLower(strings.TrimSpace(name))]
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

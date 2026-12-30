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

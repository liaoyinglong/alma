package app

import "strings"

// Set with -ldflags -X by cmd/almapack at package time.
var (
	buildCommit string
	buildTime   string
)

// aboutBuildMeta returns "commit · builtAt" for Settings → About, or "" when
// neither was stamped (for example, plain go run / go test).
func aboutBuildMeta() string {
	var parts []string
	if c := strings.TrimSpace(buildCommit); c != "" {
		parts = append(parts, c)
	}
	if t := strings.TrimSpace(buildTime); t != "" {
		parts = append(parts, t)
	}
	return strings.Join(parts, " · ")
}

// aboutVersionCopy returns the string copied by About's copy button: the
// version alone when unstamped, or "version (commit · builtAt)" when stamped.
func aboutVersionCopy() string {
	v := aboutVersion()
	if meta := aboutBuildMeta(); meta != "" {
		return v + " (" + meta + ")"
	}
	return v
}

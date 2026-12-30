// Package clientidentity isolates the fork's OS/client identity from the
// existing Alma server protocol. Never use these names for database paths,
// keychain identities, relay device IDs, or alma:// references in messages.
package clientidentity

import (
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
)

const (
	Name   = "D-Alma"
	ID     = "com.liaoyinglong.dalma"
	Slug   = "d-alma"
	Scheme = "d-alma"
)

// Set once by main before any client work. Tests and the upstream Full
// comparator package keep the original identity unless explicitly activated.
var active bool
var captureFallback atomic.Bool

func Activate(on bool)           { active = on }
func Shared() bool               { return active }
func SetCaptureFallback(on bool) { captureFallback.Store(on) }
func CaptureFallback() bool      { return active && captureFallback.Load() }
func DisplayName() string {
	if active {
		return Name
	}
	return "Alma"
}
func URLScheme() string {
	if active {
		return Scheme
	}
	return "alma"
}
func OSID() string {
	if active {
		return ID
	}
	return "com.yetone.alma"
}
func LocalDir() string {
	if !active {
		return ""
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, Slug)
}

// ProtocolLink normalizes only D-Alma's OS scheme at the app entry point;
// shared database/ACP links keep their original protocol spelling.
func ProtocolLink(raw string) string {
	if active && strings.HasPrefix(strings.ToLower(raw), Scheme+"://") {
		return "alma://" + raw[len(Scheme)+3:]
	}
	return raw
}

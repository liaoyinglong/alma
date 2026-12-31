//go:build alma_lite

package liteprofile

// Enabled is a build-time constant in a physically Lite distribution. Inlining
// eliminates unreachable product registrations before the Go linker runs.
// Keep shared routes and consumers outside product-only branches.
func Enabled() bool { return true }

// Compiled is immutable and lets physical runtime branches disappear at link time.
const Compiled = true

//go:build !alma_lite

package liteprofile

import "os"

// Enabled defaults to Lite in a source/Full build, with runtime opt-out for comparison.
func Enabled() bool { return os.Getenv("ALMA_LITE") != "0" }

// Compiled is immutable and lets physical runtime branches disappear at link time.
const Compiled = false

//go:build !alma_lite

package app

// Only packaged Lite opts into this compile-time registration gate.
const desktopCompiledLite = false

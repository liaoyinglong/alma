package main

import (
	"strings"
)

// Preserve GOFLAGS including the runtime overlay, and any existing tags.
// mygo productionTags reads this value and adds mygo_noinspector.
func withLiteDesktopTag(flags string) string {
	fields := strings.Fields(flags)
	for i, f := range fields {
		if tags, ok := strings.CutPrefix(f, "-tags="); ok {
			for _, tag := range strings.Split(tags, ",") {
				if tag == "alma_lite" {
					return flags
				}
			}
			fields[i] = f + ",alma_lite"
			return strings.Join(fields, " ")
		}
	}
	return strings.TrimSpace(flags + " -tags=alma_lite")
}

func (p *packer) desktopProfileEnv(env []string) []string {
	if p.profile != "lite" {
		return env
	}
	for i := len(env) - 1; i >= 0; i-- {
		if flags, ok := strings.CutPrefix(env[i], "GOFLAGS="); ok {
			env[i] = "GOFLAGS=" + withLiteDesktopTag(flags)
			return env
		}
	}
	flags, _ := output(p.wt, "go", "env", "GOFLAGS")
	return append(env, "GOFLAGS="+withLiteDesktopTag(strings.TrimSpace(flags)))
}

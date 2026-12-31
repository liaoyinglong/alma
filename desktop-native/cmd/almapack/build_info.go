package main

import (
	"os"
	"os/exec"
	"strings"
	"time"
)

// buildInfo captures the exact git commit and UTC timestamp of a packaged build.
type buildInfo struct {
	commit  string
	builtAt string
}

func safeLDFlagValue(s string) string {
	s = strings.TrimSpace(s)
	if s == "" || strings.ContainsAny(s, " \t\r\n'\"") {
		return ""
	}
	return s
}

func resolveBuildInfo(repo string) buildInfo {
	commit := safeLDFlagValue(os.Getenv("ALMA_BUILD_COMMIT"))
	if commit == "" && repo != "" {
		commit = safeLDFlagValue(gitShortCommit(repo))
	}
	builtAt := safeLDFlagValue(os.Getenv("ALMA_BUILD_TIME"))
	if builtAt == "" {
		builtAt = time.Now().UTC().Format(time.RFC3339)
	}
	return buildInfo{commit: commit, builtAt: builtAt}
}

func gitShortCommit(repo string) string {
	out, err := exec.Command("git", "-C", repo, "rev-parse", "--short", "HEAD").Output()
	if err != nil {
		return ""
	}
	hash := strings.TrimSpace(string(out))
	if hash == "" {
		return ""
	}
	dirty, err := exec.Command("git", "-C", repo, "status", "--porcelain").Output()
	if err == nil && len(strings.TrimSpace(string(dirty))) > 0 {
		hash += "-dirty"
	}
	return hash
}

func buildInfoLDFlags(info buildInfo) string {
	var parts []string
	if c := safeLDFlagValue(info.commit); c != "" {
		parts = append(parts, "-X "+gb1AppPkg+".buildCommit="+c)
	}
	if t := safeLDFlagValue(info.builtAt); t != "" {
		parts = append(parts, "-X "+gb1AppPkg+".buildTime="+t)
	}
	return strings.Join(parts, " ")
}

// mergeMyGoLDFlags combines extra linker flags with any existing MYGO_LDFLAGS
// entry in base (or the process environment) into a single MYGO_LDFLAGS entry.
func mergeMyGoLDFlags(base []string, extra string) []string {
	extra = strings.TrimSpace(extra)
	if extra == "" {
		return base
	}
	out := make([]string, 0, len(base)+1)
	found := ""
	for _, entry := range base {
		if strings.HasPrefix(entry, "MYGO_LDFLAGS=") {
			found = strings.TrimSpace(strings.TrimPrefix(entry, "MYGO_LDFLAGS="))
			continue
		}
		out = append(out, entry)
	}
	if found == "" {
		found = strings.TrimSpace(os.Getenv("MYGO_LDFLAGS"))
	}
	if found != "" {
		return append(out, "MYGO_LDFLAGS="+found+" "+extra)
	}
	return append(out, "MYGO_LDFLAGS="+extra)
}

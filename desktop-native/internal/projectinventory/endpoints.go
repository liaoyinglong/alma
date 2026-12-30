package projectinventory

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
)

// Match Core's actual endpoint conventions, including custom sessions.
// See herdr-core paths.rs, platform/windows.rs and platform/unix.rs.
func corePaths(matchApp bool) ([]string, bool) {
	home, _ := os.UserHomeDir()
	config := os.Getenv("XDG_CONFIG_HOME")
	if config == "" {
		if runtime.GOOS == "windows" {
			config = os.Getenv("APPDATA")
			if config == "" && home != "" {
				config = filepath.Join(home, "AppData", "Roaming")
			}
		} else if home != "" {
			config = filepath.Join(home, ".config")
		}
	}
	explicit := strings.TrimSpace(os.Getenv("HC_SOCKET"))
	if explicit == "" {
		explicit = configuredCoreSocket(config, home)
	}
	session := strings.TrimSpace(os.Getenv("HC_SESSION"))
	pinned := explicit != "" || session != ""
	if explicit != "" && !matchApp {
		return []string{explicit}, true
	}
	if session != "" && !validSession(session) {
		if !matchApp {
			return nil, true
		}
		session = ""
	}
	var out []string
	add := func(paths ...string) {
		for _, p := range paths {
			if !slices.Contains(out, p) {
				out = append(out, p)
			}
		}
	}
	if explicit != "" {
		add(explicit)
	}
	if runtime.GOOS == "windows" {
		pipes := windowsPipeNames()
		add(windowsCorePaths(os.Getenv("USERNAME"), session, pipes)...)
		if matchApp && session != "" {
			add(windowsCorePaths(os.Getenv("USERNAME"), "", pipes)...)
		}
		return out, pinned
	}
	state := os.Getenv("XDG_STATE_HOME")
	if state == "" && home != "" {
		state = filepath.Join(home, ".local", "state")
	}
	run := os.Getenv("XDG_RUNTIME_DIR")
	if run == "" && runtime.GOOS == "linux" {
		run = fmt.Sprintf("/run/user/%d", os.Getuid())
	}
	var roots []string
	for _, v := range []string{run, state} {
		if v != "" {
			roots = append(roots, filepath.Join(v, "herdr-core"))
		}
	}
	add(unixCorePaths(roots, session)...)
	if matchApp && session != "" {
		add(unixCorePaths(roots, "")...)
	}
	return out, pinned
}
func validSession(s string) bool {
	return s != "" && s != "." && s != ".." && !strings.ContainsAny(s, "/\\:*?\"<>|") && !strings.ContainsAny(s, "\r\n\x00")
}
func preferredSessions(session string) []string {
	if session != "" {
		return []string{session}
	}
	// Official App starts hc with the inherited session (default if unset).
	return []string{"default", "herdr-app"}
}
func windowsCorePaths(user, session string, names []string) []string {
	if user == "" {
		return nil
	}
	// The official Core retains ASCII alphanumerics in USERNAME.
	user = strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return -1
	}, user)
	prefix := "herdr-core-" + user + "-"
	var out []string
	add := func(n string) {
		p := `\\.\pipe\` + n
		if !slices.ContainsFunc(out, func(v string) bool { return strings.EqualFold(v, p) }) {
			out = append(out, p)
		}
	}
	for _, s := range preferredSessions(session) {
		add(prefix + s + ".sock")
	}
	if session != "" {
		return out
	}
	slices.Sort(names)
	for _, n := range names {
		l := strings.ToLower(n)
		p := strings.ToLower(prefix)
		if !strings.HasPrefix(l, p) || !strings.HasSuffix(l, ".sock") || strings.Contains(l, ".holder.") || strings.HasSuffix(l, ".holder.sock") {
			continue
		}
		s := n[len(prefix) : len(n)-len(".sock")]
		if validSession(s) {
			add(n)
		}
		if len(out) >= 16 {
			break
		}
	}
	return out
}
func unixCorePaths(roots []string, session string) []string {
	var out []string
	add := func(p string) {
		if !slices.Contains(out, p) {
			out = append(out, p)
		}
	}
	for _, s := range preferredSessions(session) {
		for _, r := range roots {
			add(filepath.Join(r, s+".sock"))
			add(filepath.Join(r, s, s+".sock"))
		}
	}
	if session != "" {
		return out
	}
	for _, r := range roots {
		entries, _ := os.ReadDir(r)
		for _, e := range entries {
			n := e.Name()
			if e.IsDir() && validSession(n) {
				p := filepath.Join(r, n, n+".sock")
				if st, err := os.Stat(p); err == nil && st.Mode()&os.ModeSocket != 0 {
					add(p)
				}
			} else if strings.HasSuffix(n, ".sock") && !strings.Contains(n, ".holder.") && !strings.HasSuffix(n, ".holder.sock") {
				add(filepath.Join(r, n))
			}
			if len(out) >= 16 {
				return out
			}
		}
	}
	return out
}

// Only the official top-level socket setting; do not read other saved Core
// state (which can include terminal contents). TOML basic/literal strings.
func configuredCoreSocket(config, home string) string {
	if config == "" || !filepath.IsAbs(config) || network(config) {
		return ""
	}
	f, e := os.Open(filepath.Join(config, "herdr-core", "config.toml"))
	if e != nil {
		return ""
	}
	defer f.Close()
	sc := bufio.NewScanner(io.LimitReader(f, 64<<10))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			break
		}
		key, v, ok := strings.Cut(line, "=")
		if !ok || strings.TrimSpace(key) != "socket" {
			continue
		}
		v = strings.TrimSpace(v)
		if strings.HasPrefix(v, "'") {
			if end := strings.Index(v[1:], "'"); end >= 0 {
				v = v[1 : end+1]
			} else {
				return ""
			}
		} else if strings.HasPrefix(v, "\"") {
			end := 1
			for end < len(v) {
				if v[end] == '\\' {
					end += 2
					continue
				}
				if v[end] == '"' {
					break
				}
				end++
			}
			if end >= len(v) {
				return ""
			}
			unquoted, err := strconv.Unquote(v[:end+1])
			if err != nil {
				return ""
			}
			v = unquoted
		} else {
			return ""
		}
		if strings.HasPrefix(v, "~/") && home != "" {
			v = filepath.Join(home, v[2:])
		}
		return v
	}
	return ""
}

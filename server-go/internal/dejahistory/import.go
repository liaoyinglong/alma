package dejahistory

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

var errNoExecutable = errors.New("missing_deja")

// Only the installed deja executable. No shell, aliases, script wrappers,
// framework-managed installs, or executable/path fields from HTTP input.
func executable() (string, error) {
	name := "deja"
	if runtime.GOOS == "windows" {
		name = "deja.exe"
	}
	path, err := exec.LookPath(name)
	if err == nil && filepath.IsAbs(path) {
		return path, nil
	}
	// LaunchServices/GUI daemons often have a reduced PATH. Check only fixed
	// user/OS installation directories; never search project or working paths.
	if runtime.GOOS != "windows" {
		var candidates []string
		if home, e := os.UserHomeDir(); e == nil && filepath.IsAbs(home) {
			candidates = append(candidates, filepath.Join(home, ".local", "bin", "deja"))
		}
		if runtime.GOOS == "darwin" {
			candidates = append(candidates, "/opt/homebrew/bin/deja", "/usr/local/bin/deja")
		}
		for _, p := range candidates {
			if found, e := exec.LookPath(p); e == nil {
				return found, nil
			}
		}
	}
	return "", errNoExecutable
}

func cleanSpool(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, e := range entries {
		if e.IsDir() && strings.HasPrefix(e.Name(), "import-") {
			if err := os.RemoveAll(filepath.Join(dir, e.Name())); err != nil {
				return err
			}
		}
	}
	return nil
}

// Keep Deja's own local reader/redaction policy and OS path discovery.
// Do not hand the child Alma's server/bridge/provider credentials.
func childEnv() []string {
	var env []string
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		k := strings.ToUpper(key)
		switch k {
		case "HOME", "USERPROFILE", "HOMEDRIVE", "HOMEPATH", "PATH", "SYSTEMROOT", "APPDATA", "LOCALAPPDATA", "XDG_CONFIG_HOME", "XDG_STATE_HOME", "XDG_DATA_HOME", "XDG_CACHE_HOME", "TMPDIR", "TMP", "TEMP", "LANG", "LC_ALL", "TZ":
			env = append(env, entry)
		default:
			if strings.HasPrefix(k, "DEJA_") && k != "DEJA_OFFLINE" {
				env = append(env, entry)
			}
		}
	}
	return append(env, "DEJA_OFFLINE=1")
}

func importBatch(ctx context.Context, dir string, records []Record) (ret error) {
	path, err := executable()
	if err != nil {
		return err
	}
	tmp, err := os.MkdirTemp(dir, "import-")
	if err != nil {
		return err
	}
	defer func() {
		if err := os.RemoveAll(tmp); ret == nil {
			ret = err
		}
	}()
	file, err := os.OpenFile(filepath.Join(tmp, "deja-sync-alma.jsonl"), os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(file)
	for _, r := range records {
		if err := ctx.Err(); err != nil {
			file.Close()
			return err
		}
		if strings.Contains(strings.ToLower(r.Text), "{{alma-secret:") {
			r.Text = "[REDACTED]"
		}
		if err := enc.Encode(r); err != nil {
			file.Close()
			return err
		}
	}
	if err := file.Close(); err != nil {
		return err
	}
	cmd := exec.CommandContext(ctx, path, "sync", "import", tmp)
	cmd.Env = childEnv()
	cmd.Dir = tmp
	// stdout may quote real chat text in Deja's "proof". Never collect/display it.
	return cmd.Run()
}

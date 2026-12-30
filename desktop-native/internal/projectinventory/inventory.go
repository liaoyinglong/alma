// Package projectinventory discovers existing folders. It neither manages Herdr
// sessions nor creates, prunes, checks out, or removes Git worktrees.
package projectinventory

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"
)

type Checkout struct {
	Path, Root, Branch string
	Main               bool
}
type Folder struct {
	Path, Name string
	Panels     []string
}
type Snapshot struct {
	Folders []Folder
	Trees   map[string]Checkout
}

// Key compares local paths, without changing the paths handed back to the
// workspace API. Symlink aliases and ordinary Windows case aliases are one.
func Key(path string) string {
	if !filepath.IsAbs(path) || network(path) {
		return ""
	}
	if real, e := filepath.EvalSymlinks(path); e == nil {
		path = real
	}
	path = filepath.Clean(path)
	if runtime.GOOS == "windows" {
		path = strings.ToLower(path)
	}
	return path
}
func network(p string) bool { return strings.HasPrefix(p, `\\`) || strings.HasPrefix(p, "//") }
func dir(p string) bool {
	if !filepath.IsAbs(p) || network(p) {
		return false
	}
	s, e := os.Stat(p)
	return e == nil && s.IsDir()
}

func Scan(ctx context.Context, existing, herdr []Folder) Snapshot {
	s := Snapshot{Trees: map[string]Checkout{}}
	seen := map[string]bool{}
	add := func(f Folder) {
		k := Key(f.Path)
		if k != "" && !seen[k] && dir(f.Path) {
			seen[k] = true
			if f.Name == "" {
				f.Name = filepath.Base(f.Path)
			}
			s.Folders = append(s.Folders, f)
		}
	}
	for _, f := range herdr {
		add(f)
	}
	checked := map[string]bool{}
	seeds := append(append([]Folder{}, existing...), herdr...)
	selected := map[string]bool{}
	for _, f := range seeds {
		if k := Key(f.Path); k != "" {
			selected[k] = true
		}
	}
	for _, f := range seeds {
		if ctx.Err() != nil {
			break
		}
		k := Key(f.Path)
		if k == "" || checked[k] || !dir(f.Path) {
			continue
		}
		checked[k] = true
		if _, e := os.Stat(filepath.Join(f.Path, ".git")); e != nil {
			continue
		} // not a checkout root
		family := list(ctx, f.Path)
		if len(family) == 0 || !selected[Key(family[0].Root)] {
			continue
		}
		for _, wt := range family {
			key := Key(wt.Path)
			checked[key] = true
			s.Trees[key] = wt
			add(Folder{Path: wt.Path})
		}
	}
	return s
}
func checkoutRoot(ctx context.Context, path, home string) string {
	if _, err := os.Stat(filepath.Join(path, ".git")); err == nil {
		return path
	}
	ctx, cancel := context.WithTimeout(ctx, 800*time.Millisecond)
	defer cancel()
	cmd := localGit(ctx, path, "rev-parse", "--show-toplevel")
	var out limitBuffer
	cmd.Stdout = &out
	if cmd.Run() == nil {
		top := strings.TrimSpace(out.buf.String())
		if usefulFolder(top, home) {
			return top
		}
	}
	return path
}

func localGit(ctx context.Context, path string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", path}, args...)...)
	for _, v := range os.Environ() {
		if !strings.HasPrefix(strings.ToUpper(v), "GIT_") {
			cmd.Env = append(cmd.Env, v)
		}
	}
	return cmd
}

func list(ctx context.Context, path string) []Checkout {
	ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := localGit(ctx, path, "worktree", "list", "--porcelain", "-z")
	var out limitBuffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return nil
	}
	var result []Checkout
	var root string
	for i, rec := range bytes.Split(out.buf.Bytes(), []byte{0, 0}) {
		var wt Checkout
		var sha string
		skip := false
		for _, raw := range bytes.Split(rec, []byte{0}) {
			f, v, _ := strings.Cut(string(raw), " ")
			switch f {
			case "worktree":
				wt.Path = v
			case "branch":
				wt.Branch = strings.TrimPrefix(v, "refs/heads/")
			case "HEAD":
				sha = v
			case "bare", "prunable":
				skip = true
			}
		}
		if i == 0 {
			root = wt.Path
			if skip || !dir(root) {
				return nil
			}
		} // no usable primary checkout
		if skip || !dir(wt.Path) {
			continue
		}
		wt.Main = i == 0
		wt.Root = root
		if wt.Branch == "" {
			wt.Branch = "detached"
			if len(sha) >= 7 {
				wt.Branch += " @ " + sha[:7]
			}
		}
		result = append(result, wt)
	}
	return result
}

type limitBuffer struct{ buf bytes.Buffer }

func (b *limitBuffer) Write(p []byte) (int, error) {
	if b.buf.Len()+len(p) > 1<<20 {
		return 0, errors.New("worktree inventory too large")
	}
	return b.buf.Write(p)
}

func socketPath() string {
	for _, k := range []string{"HERDR_SOCKET_PATH", "HERDR_SOCKET"} {
		if p := os.Getenv(k); p != "" {
			return p
		}
	}
	base := os.Getenv("XDG_CONFIG_HOME")
	if runtime.GOOS == "windows" && base == "" {
		base = os.Getenv("APPDATA")
	}
	if base == "" {
		h, e := os.UserHomeDir()
		if e != nil {
			return ""
		}
		base = filepath.Join(h, ".config")
	}
	base = filepath.Join(base, "herdr")
	if n := os.Getenv("HERDR_SESSION"); n != "" && n != "default" {
		if n == "." || n == ".." || strings.ContainsAny(n, `/\:`) {
			return ""
		}
		base = filepath.Join(base, "sessions", n)
	}
	return filepath.Join(base, "herdr.sock")
}

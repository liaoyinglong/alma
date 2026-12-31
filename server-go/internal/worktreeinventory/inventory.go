// Package worktreeinventory provides read-only Git checkout relationships for existing, client-visible paths.
package worktreeinventory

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

// Scan reports only associations between paths already visible in the request.
// No sibling checkout paths are added to the response. A timeout or missing Git
// leaves other entries flat rather than guessing from names.
func Scan(parent context.Context, paths []string) map[string]Checkout {
	ctx, cancel := context.WithTimeout(parent, 2*time.Second)
	defer cancel()
	exact := map[string][]string{}
	for _, p := range paths {
		if ctx.Err() != nil {
			break
		}
		if !filepath.IsAbs(p) || network(p) {
			continue
		}
		if _, err := os.Stat(filepath.Join(p, ".git")); err != nil {
			continue
		}
		if k := Key(p); k != "" {
			exact[k] = append(exact[k], p)
		}
	}
	seen := map[string]bool{}
	result := map[string]Checkout{}
	for _, p := range paths {
		if ctx.Err() != nil {
			break
		}
		if !filepath.IsAbs(p) || network(p) {
			continue
		}
		k := Key(p)
		if seen[k] || len(exact[k]) == 0 {
			continue
		}
		seen[k] = true
		family := list(ctx, p)
		for _, c := range family {
			key := Key(c.Path)
			seen[key] = true
			roots := exact[Key(c.Root)]
			if len(roots) == 0 {
				continue
			}
			for _, path := range exact[key] {
				item := c
				item.Path, item.Root = path, roots[0]
				result[path] = item
			}
		}
	}
	return result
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

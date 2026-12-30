package projectinventory

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func git(t *testing.T, root string, args ...string) {
	t.Helper()
	c := exec.Command("git", append([]string{"-C", root}, args...)...)
	c.Env = append(os.Environ(), "GIT_AUTHOR_NAME=Fixture", "GIT_COMMITTER_NAME=Fixture", "GIT_AUTHOR_EMAIL=fixture@example.invalid", "GIT_COMMITTER_EMAIL=fixture@example.invalid")
	if b, e := c.CombinedOutput(); e != nil {
		t.Fatalf("git %s: %s", args, b)
	}
}
func TestSelectedWorktrees(t *testing.T) {
	temp := t.TempDir()
	mkdir := func(n string) string {
		p := filepath.Join(temp, n)
		if e := os.MkdirAll(p, 0700); e != nil {
			t.Fatal(e)
		}
		return p
	}
	main := mkdir("main repo")
	other := mkdir("unrelated")
	sub := mkdir("main repo/docs")
	plain := mkdir("notes")
	for _, p := range []string{main, other} {
		git(t, p, "init", "-b", "main")
		git(t, p, "commit", "--allow-empty", "-m", "fixture")
	}
	branch := filepath.Join(temp, "check out")
	det := filepath.Join(temp, "detached")
	gone := filepath.Join(temp, "gone")
	git(t, main, "worktree", "add", "-b", "topic/one", branch)
	git(t, main, "worktree", "add", "--detach", det)
	git(t, main, "worktree", "add", "--detach", gone)
	if e := os.Rename(gone, gone+".moved"); e != nil {
		t.Fatal(e)
	}
	alias := filepath.Join(temp, "alias")
	if e := os.Symlink(main, alias); e != nil {
		alias = main
	}
	s := Scan(context.Background(), []Folder{{Path: main, Name: ""}, {Path: alias, Name: ""}, {Path: sub, Name: ""}}, []Folder{{Path: plain, Name: "Notes"}, {Path: plain, Name: "Duplicate"}})
	if len(s.Folders) != 4 || len(s.Trees) != 3 || s.Trees[Key(branch)].Branch != "topic/one" || !strings.HasPrefix(s.Trees[Key(det)].Branch, "detached @ ") || !s.Trees[Key(main)].Main || Key(s.Trees[Key(branch)].Root) != Key(alias) {
		t.Fatalf("unexpected inventory: %+v", s)
	}
	// Two independent local clones/repositories must never share a group by
	// branch name, remote URL, or basename.
	both := Scan(context.Background(), []Folder{{Path: main}, {Path: other}}, nil)
	if len(both.Trees) != 4 || Key(both.Trees[Key(other)].Root) != Key(other) || Key(both.Trees[Key(branch)].Root) == Key(other) {
		t.Fatalf("unrelated repository joined same group: %+v", both.Trees)
	}
	if s := Scan(context.Background(), []Folder{{Path: sub, Name: ""}, {Path: plain, Name: ""}, {Path: branch, Name: ""}}, nil); len(s.Trees) != 0 {
		t.Fatal("nested ordinary folder expanded the parent repository")
	}
}

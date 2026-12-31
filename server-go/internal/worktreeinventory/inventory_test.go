package worktreeinventory

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestScanOnlyVisibleCheckoutFamilies(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	root := t.TempDir()
	main := filepath.Join(root, "renamed-root")
	child := filepath.Join(root, "unrelated-name")
	other := filepath.Join(root, "unrelated-repo")
	for _, p := range []string{main, other} {
		if err := os.MkdirAll(p, 0755); err != nil {
			t.Fatal(err)
		}
		for _, args := range [][]string{{"init", "-b", "main"}, {"-c", "user.email=fixture@example.invalid", "-c", "user.name=fixture", "commit", "--allow-empty", "-m", "initial"}} {
			if out, err := localGit(context.Background(), p, args...).CombinedOutput(); err != nil {
				t.Fatalf("%s: %s", err, out)
			}
		}
	}
	if out, err := localGit(context.Background(), main, "worktree", "add", "-b", "feature/test", child).CombinedOutput(); err != nil {
		t.Fatalf("%s: %s", err, out)
	}
	got := Scan(context.Background(), []string{child, main, other})
	if len(got) != 3 || got[main].Root != main || got[child].Root != main || got[child].Branch != "feature/test" || got[other].Root != other {
		t.Fatalf("%+v", got)
	}
	if got := Scan(context.Background(), []string{child}); len(got) != 0 {
		t.Fatalf("unlisted root leaked: %+v", got)
	}
}

package dejahistory

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// Optional integration check for an already installed official binary. Never
// discovers a real local index: the fixture owns HOME, XDG and Deja directories.
func TestLocalDejaCLI(t *testing.T) {
	bin := os.Getenv("D_ALMA_TEST_DEJA_BINARY")
	if bin == "" {
		t.Skip("set D_ALMA_TEST_DEJA_BINARY to test against a local official Deja binary")
	}
	if !filepath.IsAbs(bin) {
		t.Fatal("absolute path required")
	}
	dir := t.TempDir()
	for _, e := range os.Environ() {
		k, _, _ := strings.Cut(e, "=")
		if strings.HasPrefix(strings.ToUpper(k), "DEJA_") {
			t.Setenv(k, "")
		}
	}
	for _, k := range []string{"HOME", "USERPROFILE", "APPDATA", "LOCALAPPDATA", "XDG_DATA_HOME", "XDG_CACHE_HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME", "DEJA_INDEX_DIR"} {
		p := filepath.Join(dir, k)
		if err := os.MkdirAll(p, 0700); err != nil {
			t.Fatal(err)
		}
		t.Setenv(k, p)
	}
	t.Setenv("PATH", filepath.Dir(bin))
	db := fixtureSource(t)
	s := New(func() *sql.DB { return db }, dir)
	if err := s.start(filepath.Join(dir, "consent-dir")); err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	for range 2 {
		if n, c := s.action(ctx, "backfill"); n != 200 {
			t.Fatal(n, c)
		}
		s.step(ctx)
		if s.st.Error != "" || s.st.Backfill {
			t.Fatal(s.st)
		}
	}
	cmd := exec.CommandContext(ctx, bin, "search", "second", "--all", "--json")
	cmd.Env = childEnv()
	cmd.Dir = dir
	b, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	var data any
	if err := json.Unmarshal(b, &data); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"alma"`) || !strings.Contains(string(b), "first") {
		t.Fatal("expected the projected native turn in the isolated index")
	}
	files, err := os.ReadDir(s.dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range files {
		if strings.HasPrefix(f.Name(), "import-") {
			t.Fatal("leaked transfer batch")
		}
	}
}

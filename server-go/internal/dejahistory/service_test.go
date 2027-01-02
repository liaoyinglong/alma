package dejahistory

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func testService(t *testing.T) (*Service, *sql.DB) {
	t.Helper()
	db := fixtureSource(t)
	s := New(func() *sql.DB { return db }, t.TempDir())
	s.available = func() bool { return true }
	if err := s.start(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	return s, db
}

func TestAutomaticStartsAtOptInAndPersistsOnlyOnSuccess(t *testing.T) {
	s, db := testService(t)
	ctx := context.Background()
	dbReads := 0
	s.db = func() *sql.DB { dbReads++; return db }
	s.step(ctx)
	if dbReads != 0 {
		t.Fatal("disabled worker accessed history")
	}
	if status, _ := s.action(ctx, "enable"); status != 200 {
		t.Fatal(status)
	}
	s.submit = func(context.Context, []Record) error { t.Fatal("enabled toggle backfilled history"); return nil }
	s.step(ctx)
	if s.st.Cursor != 2 {
		t.Fatal(s.st)
	}
	if _, err := db.Exec("INSERT INTO usage_records(message_id,thread_id,provider_id) VALUES('a','t','native')"); err != nil {
		t.Fatal(err)
	}
	s.submit = func(context.Context, []Record) error { return errors.New("fixture failure: private record text") }
	s.step(ctx)
	if s.st.Cursor != 2 || s.st.Error != "import_failed" {
		t.Fatal(s.st)
	}
	// Restart the worker without reading transcripts or incrementing its cursor.
	resumed := New(s.db, filepath.Dir(s.dir))
	resumed.available = func() bool { return true }
	if err := resumed.start(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if resumed.st.Cursor != 2 || !resumed.st.Enabled || resumed.st.Error != "import_failed" {
		t.Fatal(resumed.st)
	}
	count := 0
	resumed.submit = func(_ context.Context, r []Record) error { count += len(r); return nil }
	if status, _ := resumed.action(ctx, "retry"); status != 200 {
		t.Fatal(status)
	}
	resumed.step(ctx)
	resumed.step(ctx)
	if count != 2 || resumed.st.Cursor != 3 || resumed.st.Error != "" {
		t.Fatal(count, resumed.st)
	}
	if status, _ := resumed.action(ctx, "disable"); status != 200 {
		t.Fatal(status)
	}
	if _, err := db.Exec("INSERT INTO usage_records(message_id,thread_id,provider_id) VALUES('a','t','native')"); err != nil {
		t.Fatal(err)
	}
	resumed.step(ctx)
	if count != 2 {
		t.Fatal(count)
	}
}
func TestBackfillIndependentOfAutomaticAndIdempotentProjection(t *testing.T) {
	s, _ := testService(t)
	ctx := context.Background()
	var first, again string
	s.submit = func(_ context.Context, r []Record) error {
		b, _ := json.Marshal(r)
		if first == "" {
			first = string(b)
		} else {
			again = string(b)
		}
		return nil
	}
	for range 2 {
		if code, _ := s.action(ctx, "backfill"); code != 200 {
			t.Fatal(code)
		}
		s.step(ctx)
	}
	if first == "" || first != again || s.st.Enabled || s.st.Backfill || s.st.Processed != 2 || s.st.Skipped != 1 {
		t.Fatalf("%+v", s.st)
	}
}
func TestLocalConsentAndNoCommandArguments(t *testing.T) {
	s, _ := testService(t)
	for _, tc := range []struct {
		name, remote, token, origin, body string
		want                              int
	}{
		{"no consent", "127.0.0.1:42", "", "", "", 403}, {"remote", "192.0.2.4:42", s.token, "", "", 403},
		{"web", "127.0.0.1:42", s.token, "https://example.invalid", "", 403},
		{"status", "127.0.0.1:42", s.token, "", "", 200}, {"argument injection", "127.0.0.1:42", s.token, "", `{"action":"backfill","path":"untrusted"}`, 400},
		{"on demand", "127.0.0.1:42", s.token, "", `{"action":"backfill"}`, 200}} {
		t.Run(tc.name, func(t *testing.T) {
			method := "GET"
			if tc.body != "" {
				method = "POST"
			}
			r := httptest.NewRequest(method, Path, strings.NewReader(tc.body))
			r.RemoteAddr = tc.remote
			r.Header.Set("Content-Type", "application/json")
			r.Header.Set("X-D-Alma-Local-Consent", tc.token)
			r.Header.Set("Origin", tc.origin)
			w := httptest.NewRecorder()
			s.ServeHTTP(w, r)
			if w.Code != tc.want {
				t.Fatal(w.Code, w.Body.String())
			}
		})
	}
}
func TestStartupRemovesOnlyItsCrashBatches(t *testing.T) {
	s := New(nil, t.TempDir())
	if err := os.MkdirAll(filepath.Join(s.dir, "import-abandoned"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(s.dir, "keep"), []byte("fixture"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := s.start(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(s.dir, "import-abandoned")); !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(s.dir, "keep")); err != nil {
		t.Fatal(err)
	}
}

func TestRestoredHistoryDoesNotSilentlyReplayOldConversations(t *testing.T) {
	s, db := testService(t)
	ctx := context.Background()
	if code, _ := s.action(ctx, "enable"); code != 200 {
		t.Fatal(code)
	}
	if _, err := db.Exec("UPDATE usage_records SET message_id='restored-replacement' WHERE rowid=2"); err != nil {
		t.Fatal(err)
	}
	s.submit = func(context.Context, []Record) error { t.Fatal("unexpected import after restore"); return nil }
	s.step(ctx)
	if s.st.Enabled || s.st.Error != "history_changed" {
		t.Fatal(s.st)
	}
}

func TestUnmeteredNativeCompletionIsQueuedAndRechecked(t *testing.T) {
	s, db := testService(t)
	ctx := context.Background()
	k := turnKey{"t", "a", "native"}
	if _, err := db.Exec("DELETE FROM usage_records WHERE message_id='a'"); err != nil {
		t.Fatal(err)
	}
	if s.epoch.Load() != nil {
		t.Fatal("enabled before opt-in")
	}
	if code, _ := s.action(ctx, "enable"); code != 200 {
		t.Fatal(code)
	}
	epoch := s.epoch.Load()
	s.remember(epoch, k)
	s.remember(epoch, k)
	if len(s.st.Pending) != 1 {
		t.Fatal(s.st.Pending)
	}
	s.submit = func(context.Context, []Record) error { return errors.New("simulated private text should not escape") }
	s.step(ctx)
	if len(s.st.Pending) != 1 || s.status().Error != "import_failed" {
		t.Fatal(s.st)
	}
	data, e := os.ReadFile(filepath.Join(s.dir, "state.json"))
	if e != nil || strings.Contains(string(data), "private text") {
		t.Fatal("checkpoint leaked error detail")
	}
	if code, _ := s.action(ctx, "retry"); code != 200 {
		t.Fatal(code)
	}
	s.submit = func(_ context.Context, r []Record) error {
		if len(r) != 2 || r[1].Text != "yes" {
			t.Fatal(r)
		}
		return nil
	}
	s.step(ctx)
	if len(s.st.Pending) != 0 || s.st.Processed != 2 {
		t.Fatal(s.st)
	}
	s.action(ctx, "disable")
	s.action(ctx, "enable")
	s.remember(epoch, k)
	if len(s.st.Pending) != 0 {
		t.Fatal("accepted completion from previous opt-in")
	}
}

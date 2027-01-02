// Package dejahistory feeds finished native chat turns to a separately installed
// local Deja Vu. No writes to Alma's database or Deja's private index.
package dejahistory

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const Path = "/api/lite/deja/history"

type Record struct {
	Harness   string    `json:"harness"`
	SessionID string    `json:"session_id"`
	Project   string    `json:"project"`
	Role      string    `json:"role"`
	Text      string    `json:"text"`
	Time      time.Time `json:"time"`
}

type Status struct {
	Enabled         bool   `json:"enabled"`
	Busy            bool   `json:"busy"`
	Available       bool   `json:"available"`
	LastSuccess     string `json:"lastSuccess"`
	Error           string `json:"error"`
	Processed       int    `json:"processed"`
	Skipped         int    `json:"skipped"`
	BackfillPending bool   `json:"backfillPending"`
}
type turnKey struct{ Thread, Message, Provider string }
type consentEpoch struct{ value byte }
type state struct {
	Pending            []turnKey
	Version            int
	Enabled            bool
	Cursor             int64
	Anchor             string
	Backfill           bool
	After, Through     int64
	LastSuccess, Error string
	Processed, Skipped int
}

type Service struct {
	db        func() *sql.DB
	dir       string
	mu        sync.Mutex
	epoch     atomic.Pointer[consentEpoch]
	token     string
	active    bool
	busy      bool
	cancel    context.CancelFunc
	st        state
	wake      chan struct{}
	submit    func(context.Context, []Record) error
	available func() bool
}

func New(db func() *sql.DB, dataDir string) *Service {
	dir := filepath.Join(dataDir, "d-alma-deja")
	s := &Service{db: db, dir: dir, wake: make(chan struct{}, 1)}
	s.available = func() bool { _, err := executable(); return err == nil }
	s.submit = func(ctx context.Context, rs []Record) error { return importBatch(ctx, dir, rs) }
	return s
}

// atomicWrite leaves the old durable state intact if write/rename fails.
func atomicWrite(dir, name string, data []byte) error {
	f, err := os.CreateTemp(dir, ".pending-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err = f.Write(data); err == nil {
		err = f.Sync()
	}
	closeErr := f.Close()
	if err != nil {
		return err
	}
	if closeErr != nil {
		return closeErr
	}
	return os.Rename(tmp, filepath.Join(dir, name))
}

func (s *Service) start(consentDir string) error {
	if err := os.MkdirAll(s.dir, 0700); err != nil {
		return err
	}
	if err := os.MkdirAll(consentDir, 0700); err != nil {
		return err
	}
	// Only the explicitly started, single D-Alma server owns this private spool.
	// Its temporary batches are never retained for retry, even after a crash.
	if err := cleanSpool(s.dir); err != nil {
		return err
	}
	v := state{Version: 1}
	data, err := os.ReadFile(filepath.Join(s.dir, "state.json"))
	if err == nil {
		if json.Unmarshal(data, &v) != nil || v.Version != 1 || v.Cursor < 0 || v.After < 0 || v.Through < v.After {
			return errors.New("invalid checkpoint")
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return err
	}
	token := hex.EncodeToString(b)
	if err := atomicWrite(consentDir, "consent", []byte(token)); err != nil {
		return err
	}
	s.mu.Lock()
	s.st = v
	s.token = token
	s.active = true
	if v.Enabled {
		s.epoch.Store(new(consentEpoch))
	}
	s.mu.Unlock()
	return nil
}

func (s *Service) Run(ctx context.Context) {
	root, err := os.UserConfigDir()
	if err != nil || s.start(filepath.Join(root, "D-Alma", "deja-history")) != nil {
		return
	}
	defer func() { s.mu.Lock(); s.active = false; s.epoch.Store(nil); s.token = ""; s.mu.Unlock() }()
	s.signal()
	tick := time.NewTicker(10 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-s.wake:
		case <-tick.C:
		}
		if ctx.Err() != nil {
			return
		}
		s.step(ctx)
	}
}
func (s *Service) signal() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}
func (s *Service) save(v state) error {
	data, err := json.Marshal(v)
	if err == nil {
		err = atomicWrite(s.dir, "state.json", data)
	}
	if err != nil {
		s.st.Error = "checkpoint_failed"
		return err
	}
	was := s.st.Enabled
	s.st = v
	if was != v.Enabled {
		if v.Enabled {
			s.epoch.Store(new(consentEpoch))
		} else {
			s.epoch.Store(nil)
		}
	}
	return nil
}

func (s *Service) status() Status {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Status{s.st.Enabled, s.busy, s.available(), s.st.LastSuccess, s.st.Error, s.st.Processed, s.st.Skipped, s.st.Backfill}
}

// A rowid is ordered by commit, but SQLite may reuse it after deletion or
// restoration. Remember an opaque identity, not source text, at the boundary.
func anchor(ctx context.Context, db *sql.DB, cursor int64) (string, error) {
	if cursor == 0 {
		return "", nil
	}
	var message, thread, provider string
	err := db.QueryRowContext(ctx, "SELECT coalesce(message_id,''),coalesce(thread_id,''),coalesce(provider_id,'') FROM usage_records WHERE rowid=?", cursor).Scan(&message, &thread, &provider)
	if err != nil {
		return "", err
	}
	b, _ := json.Marshal([]string{message, thread, provider})
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:]), nil
}

func (s *Service) action(ctx context.Context, action string) (int, string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.st
	if action != "disable" && s.busy {
		return 409, "busy"
	}
	switch action {
	case "enable", "backfill":
		if !s.available() {
			return 409, "missing_deja"
		}
		if action == "enable" && st.Enabled {
			return 200, ""
		}
		db := s.db()
		if db == nil {
			return 503, "history_unavailable"
		}
		getWater := highWater
		if action == "backfill" {
			getWater = highHistoryWater
		}
		mark, err := getWater(ctx, db)
		if err != nil {
			return 503, "history_unavailable"
		}
		if action == "enable" {
			st.Anchor, err = anchor(ctx, db, mark)
			if err != nil {
				return 503, "history_unavailable"
			}
			st.Cursor = mark
			st.Enabled = true
		} else if !st.Backfill {
			st.After = 0
			st.Through = mark
			st.Backfill = true
			st.Processed = 0
			st.Skipped = 0
		}
	case "disable":
		st.Enabled = false
		st.Pending = nil
		if !st.Backfill && s.cancel != nil {
			s.cancel()
		}
	case "retry":
		if !st.Enabled && !st.Backfill {
			return 409, "nothing_pending"
		}
	default:
		return 400, "invalid_action"
	}
	st.Error = ""
	if s.save(st) != nil {
		return 500, "checkpoint_failed"
	}
	s.signal()
	return 200, ""
}

// NativeFinished is called after persistence for an unmetered native reply.
// No SQL, filesystem operation, CLI, or user content on the chat goroutine.
// Recheck the exact opt-in epoch after acquiring the lock: a brief disable /
// re-enable must not capture an event belonging to the old consent window.
func (s *Service) NativeFinished(thread, message, provider string) {
	epoch := s.epoch.Load()
	if epoch == nil || thread == "" || message == "" || provider == "" {
		return
	}
	go s.remember(epoch, turnKey{thread, message, provider})
}
func (s *Service) remember(epoch *consentEpoch, key turnKey) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if epoch == nil || s.epoch.Load() != epoch || !s.st.Enabled {
		return
	}
	st := s.st
	for _, k := range st.Pending {
		if k == key {
			return
		}
	}
	st.Pending = append(st.Pending, key)
	if s.save(st) == nil {
		s.signal()
	}
}

// One bounded page per iteration. Disabled instances do not open/query the
// conversation store. A failed page retains its cursor for explicit retry.
func (s *Service) step(parent context.Context) {
	s.mu.Lock()
	st := s.st
	if s.busy || st.Error != "" || (!st.Enabled && !st.Backfill) {
		s.mu.Unlock()
		return
	}
	ctx, cancel := context.WithTimeout(parent, 2*time.Minute)
	s.cancel = cancel
	s.busy = true
	s.mu.Unlock()
	defer func() { cancel(); s.mu.Lock(); s.cancel = nil; s.busy = false; s.mu.Unlock() }()
	after, through := st.Cursor, int64(0)
	db := s.db()
	code := ""
	var err error
	live := !st.Backfill && len(st.Pending) > 0
	if db == nil {
		code = "history_unavailable"
	} else if live {
		// Pending native completions do not share SQLite usage row cursors.
	} else if st.Backfill {
		after, through = st.After, st.Through
	} else {
		through, err = highWater(ctx, db)
		if err != nil {
			code = "history_unavailable"
		}
	}
	if code == "" && !live && !st.Backfill && after > 0 {
		got, e := anchor(ctx, db, after)
		if errors.Is(e, sql.ErrNoRows) || (e == nil && got != st.Anchor) {
			code = "history_changed"
		} else if e != nil {
			code = "history_unavailable"
		}
	}
	if code == "" && !live && !st.Backfill && through == after {
		return
	}
	var rs []Record
	next := after
	done := false
	skipped := 0
	if code == "" {
		if live {
			k := st.Pending[0]
			rs, err = readFinishedPair(ctx, db, k.Thread, k.Message, k.Provider)
			if err != nil {
				code = "history_unavailable"
			} else if len(rs) == 0 {
				skipped = 1
			}
		} else if after > through {
			code = "history_changed"
		} else {
			read := readPage
			if st.Backfill {
				read = readHistoryPage
			}
			rs, next, done, skipped, err = read(ctx, db, after, through, 64)
			if err != nil {
				code = "history_unavailable"
			}
		}
	}
	var nextAnchor string
	if code == "" && !live && !st.Backfill {
		nextAnchor, err = anchor(ctx, db, next)
		if err != nil {
			code = "history_unavailable"
		}
	}
	if code == "" && len(rs) > 0 {
		if err = s.submit(ctx, rs); err != nil {
			if errors.Is(err, errNoExecutable) {
				code = "missing_deja"
			} else {
				code = "import_failed"
			}
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	// A disable during a live page stops it without re-enabling or advancing.
	if parent.Err() != nil || (!st.Backfill && !s.st.Enabled) {
		return
	}
	n := s.st
	if code != "" {
		n.Error = code
		if code == "history_changed" {
			n.Enabled = false
			n.Pending = nil
		}
		_ = s.save(n)
		return
	}
	if live {
		n.Pending = n.Pending[1:]
	} else if st.Backfill {
		n.After = next
		if done {
			n.Backfill = false
			n.After = 0
			n.Through = 0
		}
	} else {
		n.Cursor = next
		n.Anchor = nextAnchor
	}
	n.Processed += len(rs)
	n.Skipped += skipped
	n.LastSuccess = time.Now().UTC().Format(time.RFC3339)
	if s.save(n) == nil && (!done || (st.Backfill && n.Enabled)) {
		s.signal()
	}
}

func (s *Service) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	host, _, e := net.SplitHostPort(r.RemoteAddr)
	ip, e2 := netip.ParseAddr(host)
	s.mu.Lock()
	token := s.token
	active := s.active
	s.mu.Unlock()
	if !active {
		http.Error(w, `{"error":"unavailable"}`, 503)
		return
	}
	if e != nil || e2 != nil || !ip.Unmap().IsLoopback() || r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != "" || token == "" || subtle.ConstantTimeCompare([]byte(token), []byte(r.Header.Get("X-D-Alma-Local-Consent"))) != 1 {
		http.Error(w, `{"error":"local_desktop_only"}`, 403)
		return
	}
	switch r.Method {
	case http.MethodGet:
	case http.MethodPost:
		if strings.TrimSpace(strings.Split(r.Header.Get("Content-Type"), ";")[0]) != "application/json" {
			http.Error(w, `{"error":"invalid_action"}`, 415)
			return
		}
		var req struct {
			Action string `json:"action"`
		}
		d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024))
		d.DisallowUnknownFields()
		if d.Decode(&req) != nil || d.Decode(&struct{}{}) != io.EOF {
			http.Error(w, `{"error":"invalid_action"}`, 400)
			return
		}
		if status, code := s.action(r.Context(), req.Action); status != 200 {
			w.WriteHeader(status)
			_ = json.NewEncoder(w).Encode(map[string]string{"error": code})
			return
		}
	default:
		w.Header().Set("Allow", "GET, POST")
		http.Error(w, `{"error":"method"}`, 405)
		return
	}
	_ = json.NewEncoder(w).Encode(s.status())
}

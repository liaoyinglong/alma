package app

// Review drafts are desktop-local and never part of chat messages or server
// requests. Scope is the *actual* conversation and bound worktree, not a
// repository name, branch label, or whichever chat happens to be focused.
import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"unicode/utf8"
)

type reviewScope struct {
	Endpoint, Host, Thread, Workspace, Root string
}

func (s reviewScope) valid() bool {
	return s.Endpoint != "" && s.Thread != "" && s.Workspace != "" && s.Root != ""
}

type reviewAnchor struct {
	Path, Side, Snapshot, Source, Excerpt string
	Start, End                            int
	Relative, ExcerptClipped              bool
}

func (a reviewAnchor) valid() bool {
	return a.Path != "" && a.Snapshot != "" && a.Start > 0 && a.End >= a.Start &&
		(a.Side == "File" || a.Side == "Before" || a.Side == "After")
}

type reviewItem struct {
	ID       string
	Revision uint64
	Scope    reviewScope
	Anchor   reviewAnchor
	Comment  string
	Stale    bool
}

type reviewStore struct {
	copyMu sync.Mutex
	mu     sync.Mutex
	path   string
	loaded bool
	items  []reviewItem
	err    error
	// A successful mutation is published in memory only after durable write.
	write func(string, []byte) error
}

var reviewStores = struct {
	sync.Mutex
	byPath map[string]*reviewStore
}{byPath: map[string]*reviewStore{}}

func reviewStoreFor(path string) *reviewStore {
	reviewStores.Lock()
	defer reviewStores.Unlock()
	s := reviewStores.byPath[path]
	if s == nil {
		s = &reviewStore{path: path, write: reviewAtomicWrite}
		reviewStores.byPath[path] = s
	}
	return s
}

func reviewAtomicWrite(path string, data []byte) error {
	if path == "" {
		return errors.New("review storage unavailable")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".review-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	if _, err = f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err = f.Close(); err != nil {
		return err
	}
	return os.Rename(f.Name(), path)
}

func (s *reviewStore) loadLocked() error {
	if s.loaded {
		return s.err
	}
	s.loaded = true
	if s.path == "" {
		s.err = errors.New("review storage unavailable")
		return s.err
	}
	b, err := os.ReadFile(s.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err == nil {
		err = json.Unmarshal(b, &s.items)
	}
	s.err = err
	return err
}

func (s *reviewStore) list(scope reviewScope) ([]reviewItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return nil, err
	}
	var items []reviewItem
	for _, item := range s.items {
		if item.Scope == scope {
			items = append(items, item)
		}
	}
	return items, nil
}

func (s *reviewStore) replaceLocked(items []reviewItem) error {
	if err := s.loadLocked(); err != nil {
		return err
	}
	b, err := json.MarshalIndent(items, "", "  ")
	if err == nil {
		err = s.write(s.path, b)
	}
	if err == nil {
		s.items = items
	}
	return err
}

func (s *reviewStore) save(item reviewItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !item.Scope.valid() || !item.Anchor.valid() || strings.TrimSpace(item.Comment) == "" {
		return errors.New("review needs a workspace, source location, and comment")
	}
	if err := s.loadLocked(); err != nil {
		return err
	}
	items := append([]reviewItem(nil), s.items...)
	if item.ID == "" {
		var id [16]byte
		if _, err := rand.Read(id[:]); err != nil {
			return err
		}
		item.ID, item.Revision = hex.EncodeToString(id[:]), 1
		items = append(items, item)
	} else {
		found := false
		for i, old := range items {
			if old.ID != item.ID {
				continue
			}
			if old.Scope != item.Scope || old.Revision != item.Revision {
				return errors.New("review changed; reopen it to edit")
			}
			item.Revision++
			items[i], found = item, true
			break
		}
		if !found {
			return errors.New("review was already removed")
		}
	}
	return s.replaceLocked(items)
}

func (s *reviewStore) remove(frozen []reviewItem) ([]reviewItem, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return nil, err
	}
	match := make(map[string]reviewItem, len(frozen))
	for _, item := range frozen {
		match[item.ID] = item
	}
	var kept, removed []reviewItem
	for _, item := range s.items {
		if f, ok := match[item.ID]; ok && f.Scope == item.Scope && f.Revision == item.Revision {
			removed = append(removed, item)
		} else {
			kept = append(kept, item)
		}
	}
	if len(removed) == 0 {
		return nil, nil
	}
	if err := s.replaceLocked(kept); err != nil {
		return nil, err
	}
	return removed, nil
}

func (s *reviewStore) restore(batch []reviewItem) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return err
	}
	items := append([]reviewItem(nil), s.items...)
	exists := map[string]bool{}
	for _, item := range items {
		exists[item.ID] = true
	}
	for _, item := range batch {
		if !exists[item.ID] {
			item.Revision++ // a stale prior batch cannot clear a restored item
			items = append(items, item)
			exists[item.ID] = true
		}
	}
	return s.replaceLocked(items)
}

// Mark a review against another observed snapshot, without relocating it.
// Merely opening a file from another worktree/host/thread cannot mark it.
func (s *reviewStore) observe(scope reviewScope, anchor reviewAnchor) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.loadLocked(); err != nil {
		return err
	}
	items := append([]reviewItem(nil), s.items...)
	changed := false
	for i, item := range items {
		a := item.Anchor
		if item.Scope == scope && a.Path == anchor.Path && a.Source == anchor.Source &&
			a.Snapshot != anchor.Snapshot && !item.Stale {
			items[i].Stale = true
			items[i].Revision++
			changed = true
		}
	}
	if !changed {
		return nil
	}
	return s.replaceLocked(items)
}

func reviewDigest(s string) string {
	hash := sha256.Sum256([]byte(s))
	return hex.EncodeToString(hash[:])
}

const reviewExcerptLimit = 1200

func reviewClip(s string) (string, bool) {
	if len(s) <= reviewExcerptLimit {
		return s, false
	}
	n := reviewExcerptLimit
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n], true
}

func reviewWhere(a reviewAnchor) string {
	lin := fmt.Sprintf("%d", a.Start)
	if a.End != a.Start {
		lin += fmt.Sprintf("–%d", a.End)
	}
	if a.Relative {
		lin = "excerpt lines " + lin
	} else {
		lin = "L" + lin
	}
	return fmt.Sprintf("%s:%s [%s]", a.Path, lin, a.Side)
}

func reviewPayload(items []reviewItem) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Review feedback (%d comments)\n", len(items))
	if len(items) > 0 {
		fmt.Fprintf(&b, "Workspace: %s\n", items[0].Scope.Root)
	}
	for i, item := range items {
		fmt.Fprintf(&b, "\n%d. %s", i+1, reviewWhere(item.Anchor))
		if item.Anchor.Source != "file" {
			fmt.Fprintf(&b, " · %s", item.Anchor.Source)
		}
		if item.Stale {
			b.WriteString(" (older snapshot; verify location)")
		}
		if item.Anchor.Excerpt != "" {
			b.WriteString("\n   Original excerpt:\n")
			for _, line := range strings.Split(item.Anchor.Excerpt, "\n") {
				fmt.Fprintf(&b, "     %s\n", line)
			}
			if item.Anchor.ExcerptClipped {
				b.WriteString("     … (excerpt clipped)\n")
			}
		} else {
			b.WriteByte('\n')
		}
		fmt.Fprintf(&b, "   Review: %s\n", item.Comment)
	}
	return strings.TrimSuffix(b.String(), "\n")
}

// Clipboard and clearing cannot be one OS transaction: write the exact
// frozen batch, then compare IDs/revisions before removing only that batch.
// On a disk failure the copied comments stay available for retry.
func (s *reviewStore) copyAll(scope reviewScope, clipboard func(string) error) (int, []reviewItem, error) {
	if !s.copyMu.TryLock() {
		return 0, nil, errors.New("review copy already in progress")
	}
	defer s.copyMu.Unlock()
	items, err := s.list(scope)
	if err != nil || len(items) == 0 {
		return 0, nil, err
	}
	if err = clipboard(reviewPayload(items)); err != nil {
		return 0, nil, err
	}
	removed, err := s.remove(items)
	return len(items), removed, err
}

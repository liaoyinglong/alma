package chromerelay

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/yetone/alma/server-go/internal/jsonx"
)

func dialInstance(t *testing.T, f *fixture, instance, origin string) *ext {
	t.Helper()
	tok := f.hub.Token(context.Background()).(string)
	u := "ws" + strings.TrimPrefix(f.srv.URL, "http") + WSPath + "?token=" + tok + "&instance=" + instance
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	h := http.Header{}
	if origin != "" {
		h.Set("Origin", origin)
	}
	c, _, err := websocket.Dial(ctx, u, &websocket.DialOptions{HTTPHeader: h})
	if err != nil {
		t.Fatalf("dial %s: %v", instance, err)
	}
	c.SetReadLimit(1 << 20)
	e := &ext{t: t, conn: c}
	// Drain initial profile/grants push frames only when caller asks via readCommand.
	return e
}

func (e *ext) readCommand(t *testing.T) *jsonx.Object {
	t.Helper()
	for {
		m, err := e.read()
		if err != nil {
			t.Fatalf("readCommand: %v", err)
		}
		if typ, _ := m.Val("type").(string); typ == "profile" || typ == "grants" || typ == "ping" || typ == "pong" {
			continue
		}
		return m
	}
}

func TestMultiProfileParallelNamingAndPersistence(t *testing.T) {
	dataDir := t.TempDir()
	f := newFixture(t, Config{DataDir: dataDir})
	const orig = "chrome-extension://ext"

	a := dialInstance(t, f, "inst-a", orig)
	b := dialInstance(t, f, "inst-b", orig)
	p := dialInstance(t, f, "inst-p", orig)
	waitFor(t, "three profiles connected", func() bool {
		return len(f.hub.Profiles()) == 3
	})

	// Auto-named Profile 1, Profile 2, Profile 3.
	profs := f.hub.Profiles()
	if profs[0].Name != "Profile 1" || !profs[0].IsDefault {
		t.Fatalf("first profile = %+v", profs[0])
	}
	if profs[1].Name != "Profile 2" || profs[2].Name != "Profile 3" {
		t.Fatalf("names = %q, %q, %q", profs[0].Name, profs[1].Name, profs[2].Name)
	}

	// Rename to A, B, Personal.
	if _, err := f.hub.RenameProfile("inst-a", " A "); err != nil {
		t.Fatalf("rename A: %v", err)
	}
	if _, err := f.hub.RenameProfile("inst-b", "B"); err != nil {
		t.Fatalf("rename B: %v", err)
	}
	if _, err := f.hub.RenameProfile("inst-p", "Personal"); err != nil {
		t.Fatalf("rename Personal: %v", err)
	}

	// Duplicate name (case-insensitive & trimmed) rejected.
	if _, err := f.hub.RenameProfile("inst-b", "  a "); err == nil {
		t.Fatal("expected duplicate name conflict for '  a '")
	} else {
		var pe *ProfileError
		if !errors.As(err, &pe) || pe.Code != CodeProfileConflict {
			t.Fatalf("unexpected error: %v", err)
		}
	}

	// Take A offline; its name must remain reserved and cannot be stolen.
	a.conn.Close(websocket.StatusNormalClosure, "")
	waitFor(t, "A offline", func() bool {
		for _, v := range f.hub.Profiles() {
			if v.ID == "inst-a" {
				return !v.Connected && v.State == ProfileStateOffline
			}
		}
		return false
	})
	if _, err := f.hub.RenameProfile("inst-b", "a"); err == nil {
		t.Fatal("expected offline name 'A' to remain reserved")
	}

	// Restart hub with same DataDir: aliases and default persist.
	b.conn.Close(websocket.StatusNormalClosure, "")
	p.conn.Close(websocket.StatusNormalClosure, "")
	g := newFixture(t, Config{DataDir: dataDir, Settings: f.set})
	gProfs := g.hub.Profiles()
	if len(gProfs) != 3 {
		t.Fatalf("expected 3 persisted profiles, got %d", len(gProfs))
	}
	if gProfs[0].Name != "A" || !gProfs[0].IsDefault {
		t.Fatalf("persisted A = %+v", gProfs[0])
	}
}

func TestMultiProfileRoutingIsolationAndAmbiguity(t *testing.T) {
	f := newFixture(t, Config{DataDir: t.TempDir()})
	const orig = "chrome-extension://ext"

	a := dialInstance(t, f, "inst-a", orig)
	b := dialInstance(t, f, "inst-b", orig)
	waitFor(t, "two connected", func() bool { return len(f.hub.Profiles()) == 2 })
	_, _ = f.hub.RenameProfile("inst-a", "A")
	_, _ = f.hub.RenameProfile("inst-b", "B")

	// Serve distinct tabs with the SAME tabId (101) and SAME URL on both A and B.
	serveTabs := func(e *ext, label string) {
		go func() {
			for {
				m, err := e.read()
				if err != nil {
					return
				}
				if typ, _ := m.Val("type").(string); typ == "profile" || typ == "grants" || typ == "ping" || typ == "pong" {
					continue
				}
				id, _ := m.Val("id").(string)
				method, _ := m.Val("method").(string)
				if method == "tabs.list" {
					e.send(`{"id":"` + id + `","result":[{"id":101,"url":"https://ticket.test/1","title":"Ticket ` + label + `","active":true}]}`)
				}
			}
		}()
	}
	serveTabs(a, "from-A")
	serveTabs(b, "from-B")

	// Explicit alias "A" accesses only A.
	cands, err := f.hub.DiscoverTabs("Ticket", "", "a")
	if err != nil || len(cands) != 1 || cands[0].ProfileID != "inst-a" || cands[0].Title != "Ticket from-A" {
		t.Fatalf("explicit A discover = %+v err=%v", cands, err)
	}

	// Ambiguity across A and B returns PROFILE_AMBIGUOUS.
	_, err = f.hub.SelectUniqueTab("sess-1", "Ticket", "", "")
	var pe *ProfileError
	if !errors.As(err, &pe) || pe.Code != CodeProfileAmbiguous || len(pe.Candidates) != 2 {
		t.Fatalf("expected PROFILE_AMBIGUOUS with 2 candidates, got err=%v", err)
	}

	// Disallowing B makes A the unique match without querying B.
	if _, err := f.hub.SetProfileAllowed("inst-b", false); err != nil {
		t.Fatalf("disallow B: %v", err)
	}
	got, err := f.hub.SelectUniqueTab("sess-1", "Ticket", "", "")
	if err != nil || got.ProfileID != "inst-a" {
		t.Fatalf("unique match after disallowing B = %+v err=%v", got, err)
	}
	if _, err := f.hub.ForProfile("B").Request("tabs.list", nil); err == nil {
		t.Fatal("expected disallowed profile B to reject request")
	}

	// Binding session to A, then disconnecting A, must fail with BOUND_PROFILE_OFFLINE (no fallback).
	if _, err := f.hub.BindSession("sess-bind", "A", 101, "https://ticket.test/1"); err != nil {
		t.Fatalf("bind A: %v", err)
	}
	_, _ = f.hub.SetProfileAllowed("inst-b", true)
	a.conn.Close(websocket.StatusNormalClosure, "")
	waitFor(t, "A offline", func() bool {
		for _, v := range f.hub.Profiles() {
			if v.ID == "inst-a" {
				return !v.Connected
			}
		}
		return false
	})
	_, err = f.hub.For("sess-bind").Request("tabs.list", nil)
	if !errors.As(err, &pe) || pe.Code != CodeBoundProfileOffline {
		t.Fatalf("expected BOUND_PROFILE_OFFLINE, got err=%v", err)
	}
}

func TestReconnectOneProfileDoesNotCancelOther(t *testing.T) {
	f := newFixture(t, Config{DataDir: t.TempDir()})
	const orig = "chrome-extension://ext"

	a := dialInstance(t, f, "inst-a", orig)
	b := dialInstance(t, f, "inst-b", orig)
	waitFor(t, "two connected", func() bool { return len(f.hub.Profiles()) == 2 })
	_, _ = f.hub.RenameProfile("inst-a", "A")
	_, _ = f.hub.RenameProfile("inst-b", "B")

	resB := make(chan error, 1)
	go func() {
		_, err := f.hub.ForProfile("B").Request("tabs.list", nil)
		resB <- err
	}()
	reqB := b.readCommand(t)

	// Reconnect A while B's request is in flight.
	a2 := dialInstance(t, f, "inst-a", orig)
	defer a2.conn.Close(websocket.StatusNormalClosure, "")
	// Give eviction a moment.
	time.Sleep(30 * time.Millisecond)

	// B's request must still complete cleanly.
	b.send(`{"id":"` + reqB.Val("id").(string) + `","result":[]}`)
	if err := <-resB; err != nil {
		t.Fatalf("B request failed after A reconnected: %v", err)
	}
	_ = a.conn.Close(websocket.StatusNormalClosure, "")
}

func TestTabGrantLifecycleAndBoundary(t *testing.T) {
	f := newFixture(t, Config{DataDir: t.TempDir()})
	const orig = "chrome-extension://ext"

	a := dialInstance(t, f, "inst-a", orig)
	defer a.conn.Close(websocket.StatusNormalClosure, "")
	waitFor(t, "A connected", func() bool { return len(f.hub.Profiles()) == 1 })
	_, _ = f.hub.RenameProfile("inst-a", "A")

	// No grant yet -> required.
	_, err := f.hub.CheckTabGrant("chat-1", "inst-a", 42, "read")
	var pe *ProfileError
	if !errors.As(err, &pe) || pe.Code != CodeTabGrantRequired {
		t.Fatalf("expected TAB_GRANT_REQUIRED, got %v", err)
	}

	// Request grant (eval is stripped by sanitizeScope).
	g, err := f.hub.RequestTabGrant("chat-1", "A", 42, "https://app.test/dashboard", "Dashboard", []string{"read", "scroll", "eval"})
	if err != nil {
		t.Fatalf("request grant: %v", err)
	}
	if g.Status != GrantStatusPending {
		t.Fatalf("expected pending, got %s", g.Status)
	}
	for _, s := range g.Scope {
		if s == "eval" {
			t.Fatal("eval must never be grantable")
		}
	}

	// Pending grant cannot execute yet.
	if _, err := f.hub.CheckTabGrant("chat-1", "inst-a", 42, "read"); err == nil {
		t.Fatal("pending grant must not authorize actions")
	}

	// Approve grant.
	g, err = f.hub.ApproveTabGrant(g.ID)
	if err != nil || g.Status != GrantStatusApproved {
		t.Fatalf("approve grant: %+v err=%v", g, err)
	}
	if _, err := f.hub.CheckTabGrant("chat-1", "inst-a", 42, "read"); err != nil {
		t.Fatalf("expected approved read to pass: %v", err)
	}
	// Different tab is NOT covered.
	if _, err := f.hub.CheckTabGrant("chat-1", "inst-a", 99, "read"); err == nil {
		t.Fatal("grant must not expand to another tab")
	}
	// Scope outside grant is denied.
	if _, err := f.hub.CheckTabGrant("chat-1", "inst-a", 42, "click"); !errors.As(err, &pe) || pe.Code != CodeTabGrantScopeDenied {
		t.Fatalf("expected TAB_GRANT_SCOPE_DENIED, got %v", err)
	}

	// Cross-origin navigation invalidates grant.
	f.hub.mu.Lock()
	f.hub.handleTabEventLocked("inst-a", "navigated", 42, "https://other.test/page")
	f.hub.mu.Unlock()
	if _, err := f.hub.CheckTabGrant("chat-1", "inst-a", 42, "read"); !errors.As(err, &pe) || pe.Code != CodeTabGrantInvalidated {
		t.Fatalf("expected TAB_GRANT_INVALIDATED after origin change, got %v", err)
	}

	// Revoking a new grant stops further actions.
	g2, _ := f.hub.RequestTabGrant("chat-1", "A", 43, "https://app.test/list", "List", []string{"read", "filter"})
	_, _ = f.hub.ApproveTabGrant(g2.ID)
	if _, err := f.hub.RevokeTabGrant(g2.ID, "user stopped"); err != nil {
		t.Fatalf("revoke: %v", err)
	}
	if _, err := f.hub.CheckTabGrant("chat-1", "inst-a", 43, "read"); !errors.As(err, &pe) || pe.Code != CodeTabGrantRevoked {
		t.Fatalf("expected TAB_GRANT_REVOKED, got %v", err)
	}
}

func (e *ext) readReply(t *testing.T, id string) *jsonx.Object {
	t.Helper()
	for {
		m, err := e.read()
		if err != nil {
			t.Fatalf("readReply(%s): %v", id, err)
		}
		if typ, _ := m.Val("type").(string); typ == "reply" && m.Val("id") == id {
			return m
		}
	}
}

func (e *ext) sendJSON(t *testing.T, raw string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := e.conn.Write(ctx, websocket.MessageText, []byte(raw)); err != nil {
		t.Fatalf("sendJSON: %v", err)
	}
}

func TestClientActionsOverWebSocket(t *testing.T) {
	f := newFixture(t, Config{DataDir: t.TempDir()})
	const orig = "chrome-extension://ext"

	a := dialInstance(t, f, "inst-a", orig)
	defer a.conn.Close(websocket.StatusNormalClosure, "")
	b := dialInstance(t, f, "inst-b", orig)
	defer b.conn.Close(websocket.StatusNormalClosure, "")
	waitFor(t, "two profiles connected", func() bool {
		return len(f.hub.Profiles()) == 2
	})

	// Rename profile A over WS.
	a.sendJSON(t, `{"id":"r1","type":"profile.rename","name":"Work"}`)
	rep := a.readReply(t, "r1")
	if rep.Val("ok") != true {
		t.Fatalf("profile.rename failed: %v", rep)
	}
	prof, _ := jsonx.AsObject(rep.Val("profile"))
	if prof == nil || prof.Val("name") != "Work" {
		t.Fatalf("expected renamed profile Work, got %v", rep)
	}

	// Duplicate rename from B is rejected with conflict code.
	b.sendJSON(t, `{"id":"r2","type":"profile.rename","name":" work "}`)
	rep = b.readReply(t, "r2")
	if rep.Val("ok") != false || rep.Val("code") != CodeProfileConflict {
		t.Fatalf("expected conflict reply, got %v", rep)
	}

	// Allow toggle and default over WS.
	b.sendJSON(t, `{"id":"r3","type":"profile.allow","allowed":false}`)
	rep = b.readReply(t, "r3")
	if rep.Val("ok") != true {
		t.Fatalf("profile.allow failed: %v", rep)
	}
	prof, _ = jsonx.AsObject(rep.Val("profile"))
	if prof == nil || prof.Val("allowed") != false {
		t.Fatalf("expected allowed=false, got %v", rep)
	}

	b.sendJSON(t, `{"id":"r4","type":"profile.default"}`)
	rep = b.readReply(t, "r4")
	if rep.Val("ok") != true {
		t.Fatalf("profile.default failed: %v", rep)
	}
	prof, _ = jsonx.AsObject(rep.Val("profile"))
	if prof == nil || prof.Val("isDefault") != true {
		t.Fatalf("expected isDefault=true, got %v", rep)
	}

	// Grant approve/revoke over WS; B cannot approve A's grant.
	g, err := f.hub.RequestTabGrant("chat-1", "inst-a", 10, "https://app.test", "App", []string{"read"})
	if err != nil {
		t.Fatalf("RequestTabGrant: %v", err)
	}
	b.sendJSON(t, `{"id":"r5","type":"grant.approve","grantId":"`+g.ID+`"}`)
	rep = b.readReply(t, "r5")
	if rep.Val("ok") != false || rep.Val("code") != CodeTabGrantScopeDenied {
		t.Fatalf("expected cross-profile grant denied, got %v", rep)
	}

	a.sendJSON(t, `{"id":"r6","type":"grant.approve","grantId":"`+g.ID+`"}`)
	rep = a.readReply(t, "r6")
	if rep.Val("ok") != true {
		t.Fatalf("grant.approve failed: %v", rep)
	}
	grant, _ := jsonx.AsObject(rep.Val("grant"))
	if grant == nil || grant.Val("status") != GrantStatusApproved {
		t.Fatalf("expected approved grant, got %v", rep)
	}

	a.sendJSON(t, `{"id":"r7","type":"grant.revoke","grantId":"`+g.ID+`","reason":"done"}`)
	rep = a.readReply(t, "r7")
	if rep.Val("ok") != true {
		t.Fatalf("grant.revoke failed: %v", rep)
	}
	grant, _ = jsonx.AsObject(rep.Val("grant"))
	if grant == nil || grant.Val("status") != GrantStatusRevoked {
		t.Fatalf("expected revoked grant, got %v", rep)
	}
}

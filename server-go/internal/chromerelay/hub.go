// Package chromerelay is the Go side of the Chrome Relay
// (electron/tools/chromeRelayManager.ts and its routes in
// electron/server.ts, B37): the extension's WebSocket at /ws/browser-relay,
// the request/response bookkeeping on it, the relay token, the extension
// folder under ~/alma, and the /api/chrome-relay/* routes that drive a tab.
//
// The Go server is the only owner of the extension's socket and the token.
// Node keeps its element-level tools (click, type, read, read-dom and the
// agent's browser tools), which send their requests through
// NodeBridgePath, and a mirror of the connection state Go pushes to it.
package chromerelay

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/yetone/alma/server-go/internal/jsonx"
)

// Group is the kill-switch name.
const Group = "chrome-relay"

// WSPath is the extension's socket.
const WSPath = "/ws/browser-relay"

// NodeBridgePath is where Node's chromeRelayManager asks Go (go mode).
const NodeBridgePath = "/__alma_go/chrome-relay-node"

// RequestTimeout is REQUEST_TIMEOUT_MS.
const RequestTimeout = 30 * time.Second

// Liveness defaults for detecting half-open / suspended MV3 extension sockets.
const (
	DefaultHeartbeatInterval = 15 * time.Second
	DefaultPongTimeout       = 10 * time.Second
	DefaultLivenessTimeout   = 45 * time.Second
	DefaultProbeTimeout      = 5 * time.Second
)

// tokenKey is the settings key the token is stored under.
const tokenKey = "chromeRelayAuthToken"

// Settings is the settings row (settings.Service).
type Settings interface {
	Stored(ctx context.Context) (*jsonx.Object, error)
	Mutate(ctx context.Context, fn func(settings *jsonx.Object) error) (*jsonx.Object, error)
}

// Config is what the hub needs.
type Config struct {
	Settings Settings
	// PushState tells Node's mirror {op:'state', seq, connected, attachedTabs}.
	PushState func(ctx context.Context, state *jsonx.Object) error
	// ExtensionSource is Node's getBundledExtensionPath() (it depends on
	// Electron's app paths).
	ExtensionSource   func(ctx context.Context) (string, error)
	PublicPort        int
	WaitReady         func(ctx context.Context) error
	Revoked           func(r *http.Request) bool // mobilePush.isRevoked
	IsPhone           func(r *http.Request) bool // isPhoneRequest
	Logf              func(format string, args ...any)
	Timeout           time.Duration    // RequestTimeout when zero
	HeartbeatInterval time.Duration    // DefaultHeartbeatInterval when zero; <0 disables heartbeat pings
	PongTimeout       time.Duration    // DefaultPongTimeout when zero
	LivenessTimeout   time.Duration    // DefaultLivenessTimeout when zero; <0 disables staleness expiry
	ProbeTimeout      time.Duration    // DefaultProbeTimeout when zero; <0 disables post-timeout probe
	Now               func() time.Time // time.Now when nil (tests)
	// Launch starts a browser (exec, detached); tests replace it.
	Launch func(path string, args ...string) error
	// GiveBackFront puts the app behind the browser in front again
	// (quiet.go); tests replace it.
	GiveBackFront func() error
	// Home is os.homedir(); tests replace it.
	Home func() (string, error)
	// DataDir is app.getPath('userData'): the extension's folder off macOS
	// and Windows.
	DataDir string
	// Markdown is Node's Turndown and Readability, for read (B71).
	Markdown *Markdown
	// Desktop hands the app on this computer a step of the install guide
	// (guide.go), DesktopHere whether one is connected; nil: never.
	Desktop     func(ctx context.Context, body *jsonx.Object) (int, any)
	DesktopHere func() bool
}

// Hub is chromeRelayManager's connection half.
type Hub struct {
	*hubCore
	// idPrefix starts the ids of the requests this view sends: "req_" (as
	// Node's) when empty; a Go turn's tools send "treq_" (tools.go).
	idPrefix string
	// session is the agent whose calls this view carries (For); none on the
	// hub itself, whose requests are a person's or Alma's own.
	session string
	// profile is an explicit profile ID or alias chosen for this view.
	profile string
}

// hubCore is the hub's state, shared by its views.
type hubCore struct {
	cfg Config

	mu        sync.Mutex
	clients   map[string]*client // live sockets keyed by client.key
	pending   map[string]*pendingReq
	counter   int
	phones    map[*client]bool
	seq       float64
	goneAt    time.Time       // when the last extension was lost
	told      map[string]bool // versions asked to reload (agent.go)
	reloading bool            // one from before 2.0 is on its way back as the new one

	// Multi-profile registry, bindings, and single-tab grants (owned by mu).
	profiles         map[string]*ProfileRecord
	sitePrefs        map[string]string
	nextProfileOrder int
	profilesLoaded   bool
	bindings         map[string]*SessionBinding
	grants           map[string]*TabGrant

	worked     map[string]bool // the agents that used the browser since their turn began (quiet.go)
	givingBack bool            // the front is being given back to an app

	refreshMu sync.Mutex
	seenMu    sync.Mutex
	seen      *seen
	seenRead  bool

	stateCh chan struct{}
	done    chan struct{}
	once    sync.Once

	tokenMu sync.Mutex
	token   any // nil: not loaded (authToken === null)

	evMu         sync.Mutex
	evNext       int
	ev           map[string][]cdpSub // OnCDPEvent's listeners, oldest first
	phoneClosers []func(int, string) // OnClosePhones

	refs     refStore // readDom's refs per tab (B71)
	bundleMu sync.Mutex
	bundle   string // the Readability bundle, once fetched
}

type reply struct {
	result any
	err    error
}

type pendingReq struct {
	ch     chan reply
	timer  *time.Timer
	method string
	tabID  any
	client *client
}

// errHung is a request whose answer threw in Node's handleMessage after it
// had left the pending map: its promise never settles.
var errHung = errors.New("chromerelay: the request never settles")

// New returns a hub and starts its state pusher and liveness monitor.
func New(cfg Config) *Hub {
	if cfg.Timeout == 0 {
		cfg.Timeout = RequestTimeout
	}
	if cfg.HeartbeatInterval == 0 {
		cfg.HeartbeatInterval = DefaultHeartbeatInterval
	}
	if cfg.PongTimeout == 0 {
		cfg.PongTimeout = DefaultPongTimeout
	}
	if cfg.LivenessTimeout == 0 {
		cfg.LivenessTimeout = DefaultLivenessTimeout
	}
	if cfg.ProbeTimeout == 0 {
		cfg.ProbeTimeout = DefaultProbeTimeout
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Logf == nil {
		cfg.Logf = log.Printf
	}
	if cfg.GiveBackFront == nil {
		cfg.GiveBackFront = giveBackFront
	}
	h := &Hub{hubCore: &hubCore{
		cfg:     cfg,
		clients: map[string]*client{},
		pending: map[string]*pendingReq{},
		phones:  map[*client]bool{},
		goneAt:  cfg.Now(),
		told:    map[string]bool{},
		worked:  map[string]bool{},
		stateCh: make(chan struct{}, 1),
		done:    make(chan struct{}),
	}}
	go h.pushLoop()
	if cfg.HeartbeatInterval > 0 || cfg.LivenessTimeout > 0 || cfg.PongTimeout > 0 {
		go h.heartbeatLoop()
	}
	return h
}

// Close stops the state pusher and closes all connected profile sockets.
func (h *Hub) Close() {
	h.once.Do(func() { close(h.done) })
	h.mu.Lock()
	list := make([]*client, 0, len(h.clients))
	for _, c := range h.clients {
		list = append(list, c)
	}
	h.mu.Unlock()
	for _, c := range list {
		c.closeAfterQueued(websocket.StatusGoingAway, "")
	}
}

// ---- connection state --------------------------------------------------

func (h *Hub) now() time.Time {
	return h.cfg.Now()
}

// isStaleLocked reports whether c has missed its liveness ceiling or an
// in-flight ping/probe deadline without any incoming extension activity (h.mu held).
func (h *Hub) isStaleLocked(c *client, now time.Time) bool {
	if h.cfg.LivenessTimeout > 0 && !c.lastActivity.IsZero() && now.Sub(c.lastActivity) >= h.cfg.LivenessTimeout {
		return true
	}
	if !c.pingSentAt.IsZero() && !c.pingDeadline.IsZero() && !now.Before(c.pingDeadline) {
		return true
	}
	return false
}

// evictClientLocked tears down c if it is still the registered socket for its key (h.mu held).
// Other profiles' sockets and pending requests are untouched.
func (h *Hub) evictClientLocked(c *client, reason string) {
	if c == nil || h.clients[c.key] != c {
		return
	}
	delete(h.clients, c.key)
	c.attached = []any{}
	h.rejectPendingForLocked(c, reason)
	if len(h.clients) == 0 {
		h.goneAt = h.now()
	}
	h.changed()
}

// evictStaleClientsLocked checks liveness of all connected sockets and evicts dead/stale ones (h.mu held).
// Caller must call abort() on each returned client after releasing h.mu.
func (h *Hub) evictStaleClientsLocked(now time.Time) []*client {
	var dead []*client
	for _, c := range h.clients {
		if !c.open() || h.isStaleLocked(c, now) {
			h.cfg.Logf("Chrome Relay extension (%s) unresponsive/stale; closing dead socket", c.key)
			h.evictClientLocked(c, "Chrome extension connection lost (unresponsive)")
			dead = append(dead, c)
		}
	}
	return dead
}

func abortClients(list []*client) {
	for _, c := range list {
		c.abort()
	}
}

// Connected reports whether at least one extension profile socket is open and live.
func (h *Hub) Connected() bool {
	h.mu.Lock()
	dead := h.evictStaleClientsLocked(h.now())
	alive := len(h.clients) > 0
	h.mu.Unlock()
	abortClients(dead)
	return alive
}

// AttachedTabs returns the attachedTabs list for the active/primary profile.
func (h *Hub) AttachedTabs() any {
	h.mu.Lock()
	dead := h.evictStaleClientsLocked(h.now())
	var attached any = []any{}
	if c := h.primaryClientLocked(); c != nil {
		if tabs, ok := c.attached.([]any); ok {
			attached = tabs
		}
	} else {
		for _, c := range h.clients {
			if tabs, ok := c.attached.([]any); ok {
				attached = tabs
				break
			}
		}
	}
	h.mu.Unlock()
	abortClients(dead)
	return attached
}

// state is the mirror Node keeps (h.mu held).
func (h *Hub) state() *jsonx.Object {
	o := jsonx.NewObject()
	o.Set("seq", h.seq)
	o.Set("connected", len(h.clients) > 0)
	var attached any = []any{}
	if c := h.primaryClientLocked(); c != nil {
		if tabs, ok := c.attached.([]any); ok {
			attached = tabs
		}
	}
	o.Set("attachedTabs", attached)
	if profs := h.profilesArrayLocked(); len(profs) > 0 {
		o.Set("profiles", profs)
	}
	if def := h.defaultProfileIDLocked(); def != "" {
		o.Set("defaultProfileId", def)
	}
	return o
}

// changed bumps the state's sequence and wakes the pusher (h.mu held).
func (h *Hub) changed() {
	h.seq++
	select {
	case h.stateCh <- struct{}{}:
	default:
	}
}

// State is the mirror's current value.
func (h *Hub) State() *jsonx.Object {
	h.mu.Lock()
	dead := h.evictStaleClientsLocked(h.now())
	st := h.state()
	h.mu.Unlock()
	abortClients(dead)
	return st
}

func (h *Hub) heartbeatTickInterval() time.Duration {
	tick := 5 * time.Second
	for _, d := range []time.Duration{h.cfg.HeartbeatInterval, h.cfg.PongTimeout, h.cfg.ProbeTimeout, h.cfg.LivenessTimeout} {
		if d > 0 && d/2 < tick {
			tick = d / 2
		}
	}
	if tick < 5*time.Millisecond {
		tick = 5 * time.Millisecond
	}
	return tick
}

func (h *Hub) heartbeatLoop() {
	ticker := time.NewTicker(h.heartbeatTickInterval())
	defer ticker.Stop()
	for {
		select {
		case <-h.done:
			return
		case <-ticker.C:
			h.checkLiveness()
		}
	}
}

func (h *Hub) checkLiveness() {
	h.mu.Lock()
	now := h.now()
	dead := h.evictStaleClientsLocked(now)
	if h.cfg.HeartbeatInterval > 0 {
		for _, c := range h.clients {
			if c.pingSentAt.IsZero() && now.Sub(c.lastActivity) >= h.cfg.HeartbeatInterval {
				c.pingSentAt = now
				if h.cfg.PongTimeout > 0 {
					c.pingDeadline = now.Add(h.cfg.PongTimeout)
				}
				if !c.send([]byte(`{"type":"ping"}`)) {
					h.evictClientLocked(c, "Chrome extension disconnected")
					dead = append(dead, c)
				}
			}
		}
	}
	h.mu.Unlock()
	abortClients(dead)
}

// onClientDead is called from writeLoop when writing a frame fails.
func (h *Hub) onClientDead(c *client) {
	h.disconnect(c)
}

func (h *Hub) pushLoop() {
	for {
		select {
		case <-h.done:
			return
		case <-h.stateCh:
		}
		if h.cfg.PushState == nil {
			continue
		}
		st := h.State()
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		if err := h.cfg.PushState(ctx, st); err != nil {
			h.cfg.Logf("[ChromeRelay] state to Node: %v", err)
		}
		cancel()
	}
}

// connect registers a profile socket under c.key. A newer socket for the SAME
// instance replaces only that instance's previous socket; other profiles are untouched.
func (h *Hub) connect(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if c.key == "" {
		c.key = clientKey(c.instance, c.origin)
	}
	if prev := h.clients[c.key]; prev != nil && prev != c {
		h.rejectPendingForLocked(prev, "Chrome extension reconnected")
		prev.closeAfterQueued(websocket.StatusNoStatusRcvd, "")
	}
	now := h.now()
	c.since = now
	c.lastActivity = now
	c.pingSentAt = time.Time{}
	c.pingDeadline = time.Time{}
	if c.attached == nil {
		c.attached = []any{}
	}
	h.clients[c.key] = c
	h.ensureProfileLocked(c.key, c.origin, c.version, c.agent, now)
	if len(h.grants) > 0 {
		h.pushGrantsToClientLocked(c.key)
	}
	h.changed()
	go h.settled(c)
}

// disconnect removes c only if it is still the registered socket for its key.
func (h *Hub) disconnect(c *client) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.evictClientLocked(c, "Chrome extension disconnected")
}

// pruneAttachedTabLocked removes tabID from c's cached attachedTabs list when
// tabs.close succeeds so status never lags behind a closed tab (h.mu held).
func (h *Hub) pruneAttachedTabLocked(c *client, tabID any) {
	if c == nil || isUndef(tabID) || tabID == nil {
		return
	}
	tabs, ok := c.attached.([]any)
	if !ok || len(tabs) == 0 {
		return
	}
	filtered := make([]any, 0, len(tabs))
	removed := false
	for _, t := range tabs {
		if strictEq(t, tabID) {
			removed = true
			continue
		}
		filtered = append(filtered, t)
	}
	if removed {
		c.attached = filtered
		h.changed()
	}
}

// rejectPendingForLocked fails only requests belonging to client c (h.mu held).
func (h *Hub) rejectPendingForLocked(c *client, reason string) {
	for id, p := range h.pending {
		if p.client != c {
			continue
		}
		p.timer.Stop()
		p.ch <- reply{err: errors.New(reason)}
		delete(h.pending, id)
	}
}

// message is handleMessage(data, from) for one parsed frame.
func (h *Hub) message(c *client, data any) {
	o, ok := jsonx.AsObject(data)
	if !ok {
		if data == nil {
			h.cfg.Logf("Chrome Relay message error: TypeError: Cannot read properties of null (reading 'id')")
		}
		return // a primitive or an array: no id, no type
	}
	var emit func()
	var runAction func()
	var pruneRefs any
	h.mu.Lock()
	defer func() {
		h.mu.Unlock()
		if pruneRefs != nil {
			h.refs.delete(pruneRefs)
		}
		if emit != nil {
			emit()
		}
		if runAction != nil {
			runAction()
		}
	}()
	if h.clients[c.key] != c {
		return
	}
	c.lastActivity = h.now()
	c.pingSentAt = time.Time{}
	c.pingDeadline = time.Time{}
	if id, ok := o.Val("id").(string); ok && id != "" {
		if p := h.pending[id]; p != nil {
			delete(h.pending, id)
			p.timer.Stop()
			if e := field(o, "error"); truthy(e) {
				msg, ok := errorMessage(e)
				if !ok {
					// new Error(msg) threw: the promise is left unsettled.
					h.cfg.Logf("Chrome Relay message error: TypeError: %v", errNoPrimitive)
					p.ch <- reply{err: errHung}
					return
				}
				p.ch <- reply{err: errors.New(msg)}
			} else {
				if p.method == "tabs.close" && !isUndef(p.tabID) && p.tabID != nil {
					h.pruneAttachedTabLocked(p.client, p.tabID)
					pruneRefs = p.tabID
				}
				p.ch <- reply{result: field(o, "result")}
			}
			return
		}
	}
	typ := o.Val("type")
	if typ == "status" {
		if tabs, ok := o.Val("attachedTabs").([]any); ok {
			c.attached = tabs
			h.changed()
			return
		}
	}
	if typ == "ping" {
		if c.open() {
			c.send([]byte(`{"type":"pong"}`))
		}
		return
	}
	if typ == "pong" {
		return
	}
	if typ == "hello" {
		h.hello(c, o)
		return
	}
	if typ == "tab_event" {
		ev, _ := o.Val("event").(string)
		tabID, _ := o.Val("tabId").(float64)
		tabURL, _ := o.Val("url").(string)
		h.handleTabEventLocked(c.key, ev, tabID, tabURL)
		return
	}
	if typStr, ok := typ.(string); ok {
		switch typStr {
		case "profile.rename", "profile.allow", "profile.default", "grant.approve", "grant.revoke":
			reqID, _ := o.Val("id").(string)
			runAction = func() { h.handleClientAction(c, reqID, typStr, o) }
			return
		}
	}
	// a page an agent works in came over the app the user is in
	if typ == "front" {
		go h.giveBackFront()
		return
	}
	// cdp_event: to the Go listeners (G198), once the lock is let go.
	if typ == "cdp_event" {
		if method, ok := o.Val("method").(string); ok && method != "" {
			params := field(o, "params")
			tab, hasTab := o.Val("tabId").(float64)
			emit = func() { h.emit(method, params, tab, hasTab) }
		}
	}
}

// handleClientAction runs profile and grant actions initiated by the
// authenticated extension popup over /ws/browser-relay, scoped to c.key.
func (h *Hub) handleClientAction(c *client, reqID, typ string, o *jsonx.Object) {
	reply := jsonx.NewObject()
	reply.Set("type", "reply")
	if reqID != "" {
		reply.Set("id", reqID)
	}
	sendErr := func(err error) {
		reply.Set("ok", false)
		var pe *ProfileError
		if errors.As(err, &pe) {
			reply.Set("error", pe.Message)
			reply.Set("code", pe.Code)
		} else {
			reply.Set("error", err.Error())
		}
		if c.open() {
			c.send(jsonx.Marshal(reply))
		}
	}
	sendProfile := func(v ProfileView) {
		reply.Set("ok", true)
		reply.Set("profile", v.toJSON())
		if c.open() {
			c.send(jsonx.Marshal(reply))
		}
	}
	sendGrant := func(g TabGrant) {
		reply.Set("ok", true)
		reply.Set("grant", g.toJSON())
		if c.open() {
			c.send(jsonx.Marshal(reply))
		}
	}
	ownsGrant := func(grantID string) error {
		h.mu.Lock()
		defer h.mu.Unlock()
		g := h.grants[grantID]
		if g == nil {
			return &ProfileError{Code: CodeTabGrantRequired, Message: "Tab grant not found"}
		}
		if g.ProfileID != c.key {
			return &ProfileError{Code: CodeTabGrantScopeDenied, Message: "Tab grant belongs to another profile"}
		}
		return nil
	}
	switch typ {
	case "profile.rename":
		name, _ := field(o, "name").(string)
		v, err := h.RenameProfile(c.key, name)
		if err != nil {
			sendErr(err)
			return
		}
		sendProfile(v)
	case "profile.allow":
		v, err := h.SetProfileAllowed(c.key, field(o, "allowed") == true)
		if err != nil {
			sendErr(err)
			return
		}
		sendProfile(v)
	case "profile.default":
		v, err := h.SetDefaultProfile(c.key)
		if err != nil {
			sendErr(err)
			return
		}
		sendProfile(v)
	case "grant.approve":
		id, _ := field(o, "grantId").(string)
		if strings.TrimSpace(id) == "" {
			sendErr(errors.New("grantId is required"))
			return
		}
		if err := ownsGrant(id); err != nil {
			sendErr(err)
			return
		}
		g, err := h.ApproveTabGrant(id)
		if err != nil {
			sendErr(err)
			return
		}
		sendGrant(g)
	case "grant.revoke":
		id, _ := field(o, "grantId").(string)
		if strings.TrimSpace(id) == "" {
			sendErr(errors.New("grantId is required"))
			return
		}
		if err := ownsGrant(id); err != nil {
			sendErr(err)
			return
		}
		reason, _ := field(o, "reason").(string)
		g, err := h.RevokeTabGrant(id, reason)
		if err != nil {
			sendErr(err)
			return
		}
		sendGrant(g)
	}
}

// Request is sendRequest(method, params): the extension's result
// (undefinedV when it sent none), or its error.
func (h *Hub) Request(method string, params *jsonx.Object) (any, error) {
	return h.request(h.cfg.Timeout, method, params)
}

// request is Request with the time it may take, resolving the target profile client.
func (h *Hub) request(timeout time.Duration, method string, params *jsonx.Object) (any, error) {
	var targetURL string
	if params != nil {
		targetURL, _ = field(params, "url").(string)
	}
	h.mu.Lock()
	dead := h.evictStaleClientsLocked(h.now())
	c, rerr := h.resolveClientLocked(h.session, h.profile, targetURL)
	h.mu.Unlock()
	abortClients(dead)
	if rerr != nil {
		return nil, rerr
	}
	if c == nil || !c.open() {
		return nil, errors.New("Chrome extension is not connected")
	}
	return h.requestOnClient(c, timeout, method, params)
}

// requestOnClient sends a request specifically to client c without touching other profiles.
func (h *Hub) requestOnClient(c *client, timeout time.Duration, method string, params *jsonx.Object) (any, error) {
	h.mu.Lock()
	if c == nil || !c.open() || h.clients[c.key] != c {
		h.mu.Unlock()
		return nil, errors.New("Chrome extension is not connected")
	}
	h.counter++
	prefix := h.idPrefix
	if prefix == "" {
		prefix = "req_"
	}
	id := fmt.Sprintf("%s%d_%d", prefix, h.counter, time.Now().UnixMilli())
	var tabID any
	if method == "tabs.close" && params != nil {
		tabID = field(params, "tabId")
	}
	p := &pendingReq{ch: make(chan reply, 1), method: method, tabID: tabID, client: c}
	p.timer = time.AfterFunc(timeout, func() {
		var deadOnTimeout *client
		h.mu.Lock()
		if h.pending[id] == p {
			delete(h.pending, id)
			p.ch <- reply{err: fmt.Errorf("Request timed out after %dms: %s", timeout.Milliseconds(), method)}
			if h.clients[c.key] == c {
				now := h.now()
				if !c.open() || h.isStaleLocked(c, now) {
					h.evictClientLocked(c, "Chrome extension connection lost (unresponsive)")
					deadOnTimeout = c
				} else if h.cfg.ProbeTimeout > 0 {
					deadline := now.Add(h.cfg.ProbeTimeout)
					if c.pingSentAt.IsZero() {
						c.pingSentAt = now
						c.pingDeadline = deadline
						if !c.send([]byte(`{"type":"ping"}`)) {
							h.evictClientLocked(c, "Chrome extension disconnected")
							deadOnTimeout = c
						}
					} else if c.pingDeadline.IsZero() || deadline.Before(c.pingDeadline) {
						c.pingDeadline = deadline
					}
				}
			}
		}
		h.mu.Unlock()
		if deadOnTimeout != nil {
			deadOnTimeout.abort()
		}
	})
	h.pending[id] = p
	if params == nil {
		params = jsonx.NewObject()
	}
	params = h.withSession(c, method, params)
	h.workedLocked(method, params)
	msg := jsonx.NewObject()
	msg.Set("id", id)
	msg.Set("method", method)
	msg.Set("params", params)
	if !c.send(jsonx.Marshal(msg)) {
		delete(h.pending, id)
		p.timer.Stop()
		h.evictClientLocked(c, "Chrome extension disconnected")
		h.mu.Unlock()
		c.abort()
		return nil, errors.New("Chrome extension is not connected")
	}
	h.mu.Unlock()
	r := <-p.ch
	return r.result, r.err
}

// pendingCount is for tests.
func (h *Hub) pendingCount() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.pending)
}

// ---- phones ---------------------------------------------------------------

func (h *Hub) addPhone(c *client) {
	h.mu.Lock()
	h.phones[c] = true
	h.mu.Unlock()
}

func (h *Hub) dropPhone(c *client) {
	h.mu.Lock()
	delete(h.phones, c)
	h.mu.Unlock()
}

// ClosePhones closes every phone's relay socket (a paired phone was
// removed: Node closes all of its phone sockets).
func (h *Hub) ClosePhones(code int, reason string) {
	h.mu.Lock()
	list := make([]*client, 0, len(h.phones))
	for c := range h.phones {
		list = append(list, c)
	}
	h.mu.Unlock()
	for _, c := range list {
		c.closeAfterQueued(websocket.StatusCode(code), reason)
	}
	h.evMu.Lock()
	closers := append([]func(int, string){}, h.phoneClosers...)
	h.evMu.Unlock()
	for _, fn := range closers {
		fn(code, reason)
	}
}

// ---- token ----------------------------------------------------------------

// loadToken is loadToken(): a truthy stored token (h.tokenMu held).
func (h *Hub) loadToken(ctx context.Context) {
	if h.cfg.Settings == nil {
		return
	}
	o, err := h.cfg.Settings.Stored(ctx)
	if err != nil || o == nil {
		return
	}
	if v := o.Val(tokenKey); jsonx.Truthy(v) {
		h.token = v
	}
}

// generate is generateToken(): 32 random bytes in hex, saved to settings
// (a failed save is ignored; the token still holds for this run).
func (h *Hub) generate(ctx context.Context) string {
	b := make([]byte, 32)
	_, _ = rand.Read(b)
	t := hex.EncodeToString(b)
	h.token = t
	if h.cfg.Settings != nil {
		_, _ = h.cfg.Settings.Mutate(ctx, func(o *jsonx.Object) error {
			o.Set(tokenKey, t)
			return nil
		})
	}
	return t
}

// Token is getToken(): loaded, else generated. A stored token that is not a
// string is answered as it is.
func (h *Hub) Token(ctx context.Context) any {
	h.tokenMu.Lock()
	defer h.tokenMu.Unlock()
	if h.token == nil {
		h.loadToken(ctx)
	}
	if h.token == nil {
		h.generate(ctx)
	}
	return h.token
}

// Regenerate is generateToken().
func (h *Hub) Regenerate(ctx context.Context) string {
	h.tokenMu.Lock()
	defer h.tokenMu.Unlock()
	return h.generate(ctx)
}

// Validate is validateToken(token): it loads but never generates.
func (h *Hub) Validate(ctx context.Context, token string) bool {
	h.tokenMu.Lock()
	defer h.tokenMu.Unlock()
	if h.token == nil {
		h.loadToken(ctx)
	}
	if h.token == nil {
		return false
	}
	s, ok := h.token.(string)
	return ok && s == token
}

package chromerelay

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"net/url"
	"sort"
	"strings"

	"github.com/yetone/alma/server-go/internal/jsonx"
)

// Tab grant status values.
const (
	GrantStatusPending     = "pending"
	GrantStatusApproved    = "approved"
	GrantStatusRevoked     = "revoked"
	GrantStatusInvalidated = "invalidated"
)

// Grant error codes.
const (
	CodeTabGrantRequired    = "TAB_GRANT_REQUIRED"
	CodeTabGrantRevoked     = "TAB_GRANT_REVOKED"
	CodeTabGrantInvalidated = "TAB_GRANT_INVALIDATED"
	CodeTabGrantScopeDenied = "TAB_GRANT_SCOPE_DENIED"
)

// Default allowed scopes for ordinary background interaction on a user's tab.
var DefaultGrantScope = []string{"read", "scroll", "filter"}

// TabGrant represents a single-tab, revocable authorization allowing an Agent
// session to perform ordinary background actions on one specific user tab.
type TabGrant struct {
	ID          string   `json:"id"`
	Session     string   `json:"session"`
	ProfileID   string   `json:"profileId"`
	ProfileName string   `json:"profileName"`
	TabID       float64  `json:"tabId"`
	URL         string   `json:"url"`
	Origin      string   `json:"origin"`
	Title       string   `json:"title"`
	Scope       []string `json:"scope"`
	Status      string   `json:"status"`
	Reason      string   `json:"reason,omitempty"`
	CreatedAt   int64    `json:"createdAt"`
	UpdatedAt   int64    `json:"updatedAt"`
}

func (g *TabGrant) toJSON() *jsonx.Object {
	o := jsonx.NewObject()
	o.Set("id", g.ID)
	o.Set("session", g.Session)
	o.Set("profileId", g.ProfileID)
	o.Set("profileName", g.ProfileName)
	o.Set("tabId", g.TabID)
	o.Set("url", g.URL)
	o.Set("origin", g.Origin)
	o.Set("title", g.Title)
	sc := make([]any, 0, len(g.Scope))
	for _, s := range g.Scope {
		sc = append(sc, s)
	}
	o.Set("scope", sc)
	o.Set("status", g.Status)
	if g.Reason != "" {
		o.Set("reason", g.Reason)
	}
	o.Set("createdAt", float64(g.CreatedAt))
	o.Set("updatedAt", float64(g.UpdatedAt))
	return o
}

func urlOrigin(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Scheme == "" || u.Host == "" {
		return ""
	}
	return strings.ToLower(u.Scheme + "://" + u.Host)
}

func newGrantID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "grant_" + hex.EncodeToString(b)
}

// sanitizeScope restricts requested scopes to safe ordinary page interactions.
// Arbitrary eval/script execution and silent tab close are never grantable.
func sanitizeScope(requested []string) []string {
	allowed := map[string]bool{
		"read":   true,
		"scroll": true,
		"filter": true,
		"click":  true,
		"type":   true,
	}
	if len(requested) == 0 {
		out := make([]string, len(DefaultGrantScope))
		copy(out, DefaultGrantScope)
		return out
	}
	seen := map[string]bool{}
	var out []string
	for _, s := range requested {
		k := strings.ToLower(strings.TrimSpace(s))
		if allowed[k] && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	if len(out) == 0 {
		out = make([]string, len(DefaultGrantScope))
		copy(out, DefaultGrantScope)
	}
	return out
}

// RequestTabGrant creates a pending single-tab grant awaiting user approval.
func (h *Hub) RequestTabGrant(session, profileIDOrAlias string, tabID float64, rawURL, title string, scope []string) (TabGrant, error) {
	if strings.TrimSpace(session) == "" {
		session = "default"
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	rec := h.findProfileLocked(profileIDOrAlias)
	if rec == nil {
		return TabGrant{}, &ProfileError{Code: CodeProfileNotFound, Message: fmt.Sprintf("Profile %q not found", profileIDOrAlias)}
	}
	if !rec.Allowed {
		return TabGrant{}, &ProfileError{Code: CodeProfileNotAllowed, Message: fmt.Sprintf("Profile %q is not allowed for Agents", rec.Name)}
	}
	if h.grants == nil {
		h.grants = map[string]*TabGrant{}
	}
	now := h.now().UnixMilli()
	g := &TabGrant{
		ID:          newGrantID(),
		Session:     session,
		ProfileID:   rec.ID,
		ProfileName: rec.Name,
		TabID:       tabID,
		URL:         rawURL,
		Origin:      urlOrigin(rawURL),
		Title:       title,
		Scope:       sanitizeScope(scope),
		Status:      GrantStatusPending,
		CreatedAt:   now,
		UpdatedAt:   now,
	}
	h.grants[g.ID] = g
	h.pushGrantsToClientLocked(rec.ID)
	h.changed()
	return *g, nil
}

// ApproveTabGrant approves a pending grant for its single tab and origin.
func (h *Hub) ApproveTabGrant(grantID string) (TabGrant, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	g := h.grants[grantID]
	if g == nil {
		return TabGrant{}, &ProfileError{Code: CodeTabGrantRequired, Message: "Tab grant not found"}
	}
	if g.Status == GrantStatusRevoked || g.Status == GrantStatusInvalidated {
		return TabGrant{}, &ProfileError{Code: CodeTabGrantInvalidated, Message: "Tab grant is no longer valid and must be requested again"}
	}
	g.Status = GrantStatusApproved
	g.UpdatedAt = h.now().UnixMilli()
	h.pushGrantsToClientLocked(g.ProfileID)
	h.changed()
	return *g, nil
}

// RevokeTabGrant revokes an active or pending grant.
func (h *Hub) RevokeTabGrant(grantID, reason string) (TabGrant, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	g := h.grants[grantID]
	if g == nil {
		return TabGrant{}, &ProfileError{Code: CodeTabGrantRequired, Message: "Tab grant not found"}
	}
	g.Status = GrantStatusRevoked
	if strings.TrimSpace(reason) == "" {
		reason = "Revoked by user"
	}
	g.Reason = reason
	g.UpdatedAt = h.now().UnixMilli()
	h.pushGrantsToClientLocked(g.ProfileID)
	h.changed()
	return *g, nil
}

// ListTabGrants returns grants, optionally filtered by session or profileId.
func (h *Hub) ListTabGrants(session, profileID string) []TabGrant {
	h.mu.Lock()
	defer h.mu.Unlock()
	var out []TabGrant
	for _, g := range h.grants {
		if session != "" && g.Session != session {
			continue
		}
		if profileID != "" && g.ProfileID != profileID {
			continue
		}
		out = append(out, *g)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out
}

// CheckTabGrant verifies that session holds an approved grant for (profileID, tabID)
// and that the requested action is within the grant's scope.
func (h *Hub) CheckTabGrant(session, profileID string, tabID float64, action string) (TabGrant, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	var latest *TabGrant
	for _, g := range h.grants {
		if g.Session == session && g.ProfileID == profileID && g.TabID == tabID {
			if latest == nil || g.UpdatedAt > latest.UpdatedAt {
				latest = g
			}
		}
	}
	if latest == nil {
		return TabGrant{}, &ProfileError{
			Code:    CodeTabGrantRequired,
			Message: "Authorization is required to interact with this user tab",
		}
	}
	if latest.Status == GrantStatusRevoked {
		return TabGrant{}, &ProfileError{
			Code:    CodeTabGrantRevoked,
			Message: "Authorization for this user tab has been revoked",
		}
	}
	if latest.Status == GrantStatusInvalidated {
		return TabGrant{}, &ProfileError{
			Code:    CodeTabGrantInvalidated,
			Message: "Authorization for this user tab was invalidated: " + latest.Reason,
		}
	}
	if latest.Status != GrantStatusApproved {
		return TabGrant{}, &ProfileError{
			Code:    CodeTabGrantRequired,
			Message: "Authorization for this user tab is pending user approval",
		}
	}
	act := strings.ToLower(strings.TrimSpace(action))
	if act != "" {
		ok := false
		for _, s := range latest.Scope {
			if s == act {
				ok = true
				break
			}
		}
		if !ok {
			return TabGrant{}, &ProfileError{
				Code:    CodeTabGrantScopeDenied,
				Message: fmt.Sprintf("Action %q is outside the granted scope for this tab", act),
			}
		}
	}
	return *latest, nil
}

// handleTabEvent invalidates grants when a user tab closes or navigates to another origin.
// Called with h.mu held.
func (h *Hub) handleTabEventLocked(profileID, event string, tabID float64, newURL string) {
	if len(h.grants) == 0 {
		return
	}
	changed := false
	now := h.now().UnixMilli()
	for _, g := range h.grants {
		if g.ProfileID != profileID || g.TabID != tabID {
			continue
		}
		if g.Status != GrantStatusPending && g.Status != GrantStatusApproved {
			continue
		}
		switch event {
		case "removed":
			g.Status = GrantStatusInvalidated
			g.Reason = "Tab was closed"
			g.UpdatedAt = now
			changed = true
		case "navigated":
			newOrigin := urlOrigin(newURL)
			if g.Origin != "" && newOrigin != "" && newOrigin != g.Origin {
				g.Status = GrantStatusInvalidated
				g.Reason = "Tab navigated to a different origin"
				g.UpdatedAt = now
				changed = true
			}
		}
	}
	if changed {
		h.pushGrantsToClientLocked(profileID)
		h.changed()
	}
}

// pushGrantsToClientLocked sends active grants for profileID to its extension (h.mu held).
func (h *Hub) pushGrantsToClientLocked(profileID string) {
	c := h.clients[profileID]
	if c == nil || !c.open() {
		return
	}
	arr := []any{}
	for _, g := range h.grants {
		if g.ProfileID == profileID && (g.Status == GrantStatusPending || g.Status == GrantStatusApproved) {
			arr = append(arr, g.toJSON())
		}
	}
	msg := jsonx.NewObject()
	msg.Set("type", "grants")
	msg.Set("grants", arr)
	c.send(jsonx.Marshal(msg))
}

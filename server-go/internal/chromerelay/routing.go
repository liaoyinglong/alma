package chromerelay

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/yetone/alma/server-go/internal/jsonx"
)

// SessionBinding pins a chat/ACP session to a specific profile (and optionally
// a specific tab/URL) so follow-up calls stay on the same identity.
type SessionBinding struct {
	Session   string `json:"session"`
	ProfileID string `json:"profileId"`
	TabID     any    `json:"tabId,omitempty"`
	URL       string `json:"url,omitempty"`
}

// DiscoverCandidate is one matching tab from an allowed online profile.
type DiscoverCandidate struct {
	ProfileID   string  `json:"profileId"`
	ProfileName string  `json:"profileName"`
	TabID       float64 `json:"tabId"`
	Title       string  `json:"title"`
	URL         string  `json:"url"`
	Active      bool    `json:"active"`
}

func (c DiscoverCandidate) toJSON() *jsonx.Object {
	o := jsonx.NewObject()
	o.Set("profileId", c.ProfileID)
	o.Set("profileName", c.ProfileName)
	o.Set("tabId", c.TabID)
	o.Set("title", c.Title)
	o.Set("url", c.URL)
	o.Set("active", c.Active)
	return o
}

// BindSession pins a session to a profile (and optional tab/URL).
func (h *Hub) BindSession(session, profileIDOrAlias string, tabID any, rawURL string) (SessionBinding, error) {
	if strings.TrimSpace(session) == "" {
		session = "default"
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	rec := h.findProfileLocked(profileIDOrAlias)
	if rec == nil {
		return SessionBinding{}, &ProfileError{Code: CodeProfileNotFound, Message: fmt.Sprintf("Profile %q not found", profileIDOrAlias)}
	}
	if !rec.Allowed {
		return SessionBinding{}, &ProfileError{Code: CodeProfileNotAllowed, Message: fmt.Sprintf("Profile %q is not allowed for Agents", rec.Name)}
	}
	if h.bindings == nil {
		h.bindings = map[string]*SessionBinding{}
	}
	b := &SessionBinding{Session: session, ProfileID: rec.ID, TabID: tabID, URL: rawURL}
	h.bindings[session] = b
	h.changed()
	return *b, nil
}

// UnbindSession clears a session's pinned target.
func (h *Hub) UnbindSession(session string) {
	if strings.TrimSpace(session) == "" {
		session = "default"
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	delete(h.bindings, session)
	h.changed()
}

// Binding returns a copy of a session's binding, if any.
func (h *Hub) Binding(session string) *SessionBinding {
	h.mu.Lock()
	defer h.mu.Unlock()
	b := h.bindings[session]
	if b == nil {
		return nil
	}
	cp := *b
	return &cp
}

// primaryClientLocked returns the client to use when no explicit profile or
// session binding is requested: default allowed online profile, else first
// allowed online profile, else any live client (legacy fallback) (h.mu held).
func (h *Hub) primaryClientLocked() *client {
	h.ensureProfilesLoadedLocked()
	// 1. Default profile if online and allowed.
	if defID := h.defaultProfileIDLocked(); defID != "" {
		if rec := h.profiles[defID]; rec != nil && rec.Allowed {
			if c := h.clients[defID]; c != nil && c.open() {
				return c
			}
		}
	}
	// 2. First allowed online profile.
	var best *client
	var bestOrder int
	for id, c := range h.clients {
		if c == nil || !c.open() {
			continue
		}
		rec := h.profiles[id]
		if rec == nil || !rec.Allowed {
			continue
		}
		if best == nil || rec.CreatedOrder < bestOrder {
			best = c
			bestOrder = rec.CreatedOrder
		}
	}
	if best != nil {
		return best
	}
	// 3. Any live client only when no explicit routing constraint is active.
	return nil
}

// resolveClientLocked resolves the target client according to strict priority:
//  1. Explicit alias / profileId (never falls back if offline or disallowed).
//  2. Session-bound profile (never silently switches identity if offline or disallowed).
//  3. Optional site preference (host match) when allowed and online.
//  4. Default allowed online profile (or first allowed online profile).
//
// h.mu must be held.
func (h *Hub) resolveClientLocked(session, explicitProfile, targetURL string) (*client, error) {
	h.ensureProfilesLoadedLocked()
	// 1. Explicit profile alias or ID.
	if exp := strings.TrimSpace(explicitProfile); exp != "" {
		rec := h.findProfileLocked(exp)
		if rec == nil {
			return nil, &ProfileError{
				Code:    CodeProfileNotFound,
				Message: fmt.Sprintf("Chrome profile %q was not found", exp),
			}
		}
		if !rec.Allowed {
			return nil, &ProfileError{
				Code:    CodeProfileNotAllowed,
				Message: fmt.Sprintf("Chrome profile %q is not allowed for Agent use", rec.Name),
			}
		}
		c := h.clients[rec.ID]
		if c == nil || !c.open() {
			return nil, &ProfileError{
				Code:    CodeProfileOffline,
				Message: fmt.Sprintf("Chrome profile %q is offline", rec.Name),
			}
		}
		return c, nil
	}
	// 2. Session-bound profile.
	if session != "" {
		if b := h.bindings[session]; b != nil {
			rec := h.profiles[b.ProfileID]
			name := b.ProfileID
			if rec != nil {
				name = rec.Name
				if !rec.Allowed {
					return nil, &ProfileError{
						Code:    CodeProfileNotAllowed,
						Message: fmt.Sprintf("Bound Chrome profile %q is no longer allowed for Agent use", name),
					}
				}
			}
			c := h.clients[b.ProfileID]
			if c == nil || !c.open() {
				return nil, &ProfileError{
					Code:    CodeBoundProfileOffline,
					Message: fmt.Sprintf("Bound Chrome profile %q is offline; not switching to another profile", name),
				}
			}
			return c, nil
		}
	}
	// 3. Optional site preference (only when allowed & online).
	if host := extractHost(targetURL); host != "" {
		if prefID := h.sitePrefs[host]; prefID != "" {
			if rec := h.profiles[prefID]; rec != nil && rec.Allowed {
				if c := h.clients[prefID]; c != nil && c.open() {
					return c, nil
				}
			}
		}
	}
	// 4. Default or first allowed online profile.
	if c := h.primaryClientLocked(); c != nil {
		return c, nil
	}
	// If profiles exist and are connected, all are disallowed.
	for _, c := range h.clients {
		if c != nil && c.open() {
			return nil, &ProfileError{
				Code:    CodeProfileNotAllowed,
				Message: "No connected Chrome profile is allowed for Agent use",
			}
		}
	}
	return nil, nil
}

func extractHost(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	u, err := url.Parse(raw)
	if err != nil {
		return ""
	}
	return strings.ToLower(u.Hostname())
}

// DiscoverTabs queries open tabs on demand across allowed online profiles only
// (or just the explicit profile when specified). Never queries disallowed profiles.
func (h *Hub) DiscoverTabs(query, targetURL, explicitProfile string) ([]DiscoverCandidate, error) {
	h.mu.Lock()
	h.ensureProfilesLoadedLocked()
	type target struct {
		id   string
		name string
		c    *client
	}
	var targets []target
	if exp := strings.TrimSpace(explicitProfile); exp != "" {
		c, err := h.resolveClientLocked("", exp, "")
		if err != nil {
			h.mu.Unlock()
			return nil, err
		}
		if c != nil {
			name := c.key
			if rec := h.profiles[c.key]; rec != nil {
				name = rec.Name
			}
			targets = append(targets, target{id: c.key, name: name, c: c})
		}
	} else {
		for id, c := range h.clients {
			if c == nil || !c.open() {
				continue
			}
			rec := h.profiles[id]
			if rec == nil || !rec.Allowed {
				continue
			}
			targets = append(targets, target{id: id, name: rec.Name, c: c})
		}
	}
	h.mu.Unlock()

	q := strings.ToLower(strings.TrimSpace(query))
	u := strings.ToLower(strings.TrimSpace(targetURL))
	var out []DiscoverCandidate
	for _, t := range targets {
		res, err := h.requestOnClient(t.c, h.cfg.Timeout, "tabs.list", nil)
		if err != nil {
			continue
		}
		arr, ok := res.([]any)
		if !ok {
			continue
		}
		for _, item := range arr {
			title, _ := get(item, "title").(string)
			tabURL, _ := get(item, "url").(string)
			tabID, _ := get(item, "id").(float64)
			active := get(item, "active") == true
			if q != "" && !strings.Contains(strings.ToLower(title), q) && !strings.Contains(strings.ToLower(tabURL), q) {
				continue
			}
			if u != "" && !strings.Contains(strings.ToLower(tabURL), u) {
				continue
			}
			out = append(out, DiscoverCandidate{
				ProfileID:   t.id,
				ProfileName: t.name,
				TabID:       tabID,
				Title:       title,
				URL:         tabURL,
				Active:      active,
			})
		}
	}
	return out, nil
}

// SelectUniqueTab discovers matching tabs across allowed online profiles and
// returns the unique match, or a PROFILE_AMBIGUOUS error listing candidates when
// multiple profiles match without an explicit alias or binding.
func (h *Hub) SelectUniqueTab(session, query, targetURL, explicitProfile string) (DiscoverCandidate, error) {
	if exp := strings.TrimSpace(explicitProfile); exp == "" && session != "" {
		if b := h.Binding(session); b != nil {
			explicitProfile = b.ProfileID
		}
	}
	cands, err := h.DiscoverTabs(query, targetURL, explicitProfile)
	if err != nil {
		return DiscoverCandidate{}, err
	}
	if len(cands) == 0 {
		return DiscoverCandidate{}, &ProfileError{Code: CodeProfileNotFound, Message: "No matching tab found in allowed online profiles"}
	}
	if len(cands) == 1 {
		return cands[0], nil
	}
	// Check if matches span multiple profiles.
	seenProfiles := map[string]bool{}
	for _, c := range cands {
		seenProfiles[c.ProfileID] = true
	}
	if len(seenProfiles) > 1 {
		return DiscoverCandidate{}, &ProfileError{
			Code:       CodeProfileAmbiguous,
			Message:    "Multiple allowed Chrome profiles have matching tabs; please choose which profile to use",
			Candidates: cands,
		}
	}
	return cands[0], nil
}

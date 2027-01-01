package chromerelay

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/yetone/alma/server-go/internal/jsonx"
)

// Profile state values reported to clients.
const (
	ProfileStateOffline = "offline"
	ProfileStateOnline  = "online"
	ProfileStateStandby = "standby"
	ProfileStateInUse   = "in_use"
)

// Structured error codes for profile routing and grants.
const (
	CodeProfileNotFound     = "PROFILE_NOT_FOUND"
	CodeProfileOffline      = "PROFILE_OFFLINE"
	CodeProfileNotAllowed   = "PROFILE_NOT_ALLOWED"
	CodeProfileConflict     = "PROFILE_NAME_CONFLICT"
	CodeProfileAmbiguous    = "PROFILE_AMBIGUOUS"
	CodeBoundProfileOffline = "BOUND_PROFILE_OFFLINE"
)

// ProfileError carries a structured code alongside a human-readable message.
type ProfileError struct {
	Code       string
	Message    string
	Candidates []DiscoverCandidate
}

func (e *ProfileError) Error() string { return e.Message }

// ProfileRecord is the persisted identity and preferences for one Chrome
// extension installation instance. It never stores emails, logins, or profile
// personal data.
type ProfileRecord struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Browser      string `json:"browser,omitempty"`
	Version      string `json:"version,omitempty"`
	Origin       string `json:"origin,omitempty"`
	Allowed      bool   `json:"allowed"`
	IsDefault    bool   `json:"isDefault,omitempty"`
	LastSeenAt   int64  `json:"lastSeenAt"`
	CreatedOrder int    `json:"createdOrder"`
}

// ProfileView is the live status returned over HTTP and pushed to Node/Desktop.
type ProfileView struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Browser      string `json:"browser,omitempty"`
	Version      string `json:"version,omitempty"`
	Allowed      bool   `json:"allowed"`
	IsDefault    bool   `json:"isDefault"`
	Connected    bool   `json:"connected"`
	State        string `json:"state"`
	Outdated     bool   `json:"outdated,omitempty"`
	AttachedTabs int    `json:"attachedTabs"`
	LastSeenAt   int64  `json:"lastSeenAt"`
}

type profileStoreFile struct {
	Profiles  map[string]*ProfileRecord `json:"profiles"`
	SitePrefs map[string]string         `json:"sitePrefs,omitempty"`
	NextOrder int                       `json:"nextOrder"`
}

func (h *Hub) profilesFile() string {
	if h.cfg.DataDir == "" {
		return ""
	}
	return filepath.Join(h.cfg.DataDir, "chrome-profiles.json")
}

// ensureProfilesLoadedLocked reads chrome-profiles.json once (h.mu held).
func (h *Hub) ensureProfilesLoadedLocked() {
	if h.profilesLoaded {
		return
	}
	h.profilesLoaded = true
	if h.profiles == nil {
		h.profiles = map[string]*ProfileRecord{}
	}
	if h.sitePrefs == nil {
		h.sitePrefs = map[string]string{}
	}
	p := h.profilesFile()
	if p == "" {
		return
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return
	}
	var f profileStoreFile
	if json.Unmarshal(b, &f) != nil {
		return
	}
	if f.Profiles != nil {
		h.profiles = f.Profiles
	}
	if f.SitePrefs != nil {
		h.sitePrefs = f.SitePrefs
	}
	if f.NextOrder > h.nextProfileOrder {
		h.nextProfileOrder = f.NextOrder
	}
}

// saveProfilesLocked persists chrome-profiles.json (h.mu held).
func (h *Hub) saveProfilesLocked() {
	p := h.profilesFile()
	if p == "" {
		return
	}
	f := profileStoreFile{
		Profiles:  h.profiles,
		SitePrefs: h.sitePrefs,
		NextOrder: h.nextProfileOrder,
	}
	b, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return
	}
	_ = os.MkdirAll(filepath.Dir(p), 0o755)
	if err := os.WriteFile(p, b, 0o600); err != nil {
		h.cfg.Logf("[ChromeRelay] save profiles: %v", err)
	}
}

// clientKey returns the stable instance identifier for a socket.
// Legacy extensions without ?instance= map to a deterministic key.
func clientKey(instance, origin string) string {
	if id := strings.TrimSpace(instance); id != "" {
		return id
	}
	if o := strings.TrimSpace(origin); o != "" {
		return "legacy:" + o
	}
	return "legacy"
}

// normalizeAlias returns the canonical comparison key for profile aliases.
func normalizeAlias(name string) string {
	return strings.ToLower(strings.TrimSpace(name))
}

// nextDefaultNameLocked picks the smallest unused "Profile N" name (h.mu held).
func (h *Hub) nextDefaultNameLocked() string {
	used := map[string]bool{}
	for _, rec := range h.profiles {
		used[normalizeAlias(rec.Name)] = true
	}
	for n := 1; ; n++ {
		cand := "Profile " + strconv.Itoa(n)
		if !used[normalizeAlias(cand)] {
			return cand
		}
	}
}

// ensureProfileLocked creates or updates the profile record for id (h.mu held).
func (h *Hub) ensureProfileLocked(id, origin, version, agent string, now time.Time) *ProfileRecord {
	h.ensureProfilesLoadedLocked()
	rec := h.profiles[id]
	if rec == nil {
		h.nextProfileOrder++
		isFirst := len(h.profiles) == 0
		rec = &ProfileRecord{
			ID:           id,
			Name:         h.nextDefaultNameLocked(),
			Browser:      browserName(agent),
			Version:      version,
			Origin:       origin,
			Allowed:      true,
			IsDefault:    isFirst,
			LastSeenAt:   now.UnixMilli(),
			CreatedOrder: h.nextProfileOrder,
		}
		h.profiles[id] = rec
	} else {
		if origin != "" {
			rec.Origin = origin
		}
		if version != "" {
			rec.Version = version
		}
		if b := browserName(agent); b != "" {
			rec.Browser = b
		}
		rec.LastSeenAt = now.UnixMilli()
	}
	h.saveProfilesLocked()
	return rec
}

// defaultProfileIDLocked returns the current default profile ID, or "" (h.mu held).
func (h *Hub) defaultProfileIDLocked() string {
	h.ensureProfilesLoadedLocked()
	for id, rec := range h.profiles {
		if rec.IsDefault {
			return id
		}
	}
	return ""
}

// profileStateLocked computes the real connection state for a profile (h.mu held).
func (h *Hub) profileStateLocked(id string) (connected bool, state string, attachedCount int, outdated bool) {
	c := h.clients[id]
	if c == nil || !c.open() {
		return false, ProfileStateOffline, 0, false
	}
	connected = true
	if tabs, ok := c.attached.([]any); ok {
		attachedCount = len(tabs)
	}
	settledIn := c.version != "" || h.now().Sub(c.since) >= helloWait && !h.reloading
	outdated = settledIn && older(c.version, firstOwnTabs)

	// In use when this profile currently has pending requests or an active session binding.
	inUse := false
	for _, p := range h.pending {
		if p.client == c {
			inUse = true
			break
		}
	}
	if !inUse {
		for _, b := range h.bindings {
			if b.ProfileID == id {
				inUse = true
				break
			}
		}
	}
	if inUse {
		return true, ProfileStateInUse, attachedCount, outdated
	}
	// If another profile is default or currently in use, mark this one standby.
	defID := h.defaultProfileIDLocked()
	if defID != "" && defID != id {
		return true, ProfileStateStandby, attachedCount, outdated
	}
	return true, ProfileStateOnline, attachedCount, outdated
}

func (h *Hub) profileViewLocked(rec *ProfileRecord) ProfileView {
	conn, st, att, outdated := h.profileStateLocked(rec.ID)
	return ProfileView{
		ID:           rec.ID,
		Name:         rec.Name,
		Browser:      rec.Browser,
		Version:      rec.Version,
		Allowed:      rec.Allowed,
		IsDefault:    rec.IsDefault,
		Connected:    conn,
		State:        st,
		Outdated:     outdated,
		AttachedTabs: att,
		LastSeenAt:   rec.LastSeenAt,
	}
}

func (v ProfileView) toJSON() *jsonx.Object {
	o := jsonx.NewObject()
	o.Set("id", v.ID)
	o.Set("name", v.Name)
	if v.Browser != "" {
		o.Set("browser", v.Browser)
	}
	if v.Version != "" {
		o.Set("version", v.Version)
	}
	o.Set("allowed", v.Allowed)
	o.Set("isDefault", v.IsDefault)
	o.Set("connected", v.Connected)
	o.Set("state", v.State)
	if v.Outdated {
		o.Set("outdated", true)
	}
	o.Set("attachedTabs", float64(v.AttachedTabs))
	o.Set("lastSeenAt", float64(v.LastSeenAt))
	return o
}

// Profiles returns all known profiles (online and offline), ordered by creation.
func (h *Hub) Profiles() []ProfileView {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ensureProfilesLoadedLocked()
	recs := make([]*ProfileRecord, 0, len(h.profiles))
	for _, r := range h.profiles {
		recs = append(recs, r)
	}
	sort.Slice(recs, func(i, j int) bool {
		if recs[i].CreatedOrder != recs[j].CreatedOrder {
			return recs[i].CreatedOrder < recs[j].CreatedOrder
		}
		return recs[i].ID < recs[j].ID
	})
	out := make([]ProfileView, 0, len(recs))
	for _, r := range recs {
		out = append(out, h.profileViewLocked(r))
	}
	return out
}

// ProfileByIDOrAlias finds a profile record by exact ID or case-insensitive trimmed alias (h.mu held).
func (h *Hub) findProfileLocked(idOrAlias string) *ProfileRecord {
	h.ensureProfilesLoadedLocked()
	raw := strings.TrimSpace(idOrAlias)
	if raw == "" {
		return nil
	}
	if rec := h.profiles[raw]; rec != nil {
		return rec
	}
	want := normalizeAlias(raw)
	for _, rec := range h.profiles {
		if normalizeAlias(rec.Name) == want {
			return rec
		}
	}
	return nil
}

// RenameProfile renames a profile, enforcing global trimmed case-insensitive
// uniqueness across both online and offline profiles.
func (h *Hub) RenameProfile(profileID, newName string) (ProfileView, error) {
	trimmed := strings.TrimSpace(newName)
	if trimmed == "" {
		return ProfileView{}, &ProfileError{Code: CodeProfileConflict, Message: "Profile name cannot be empty"}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ensureProfilesLoadedLocked()
	rec := h.profiles[profileID]
	if rec == nil {
		return ProfileView{}, &ProfileError{Code: CodeProfileNotFound, Message: fmt.Sprintf("Profile %q not found", profileID)}
	}
	want := normalizeAlias(trimmed)
	for id, other := range h.profiles {
		if id == profileID {
			continue
		}
		if normalizeAlias(other.Name) == want {
			return ProfileView{}, &ProfileError{
				Code:    CodeProfileConflict,
				Message: fmt.Sprintf("Profile name %q is already used by another profile", trimmed),
			}
		}
	}
	rec.Name = trimmed
	h.saveProfilesLocked()
	h.changed()
	view := h.profileViewLocked(rec)
	if c := h.clients[profileID]; c != nil && c.open() {
		h.pushProfileToClientLocked(c, view)
	}
	return view, nil
}

// SetProfileAllowed enables or disables Agent access for a profile.
func (h *Hub) SetProfileAllowed(profileID string, allowed bool) (ProfileView, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ensureProfilesLoadedLocked()
	rec := h.profiles[profileID]
	if rec == nil {
		return ProfileView{}, &ProfileError{Code: CodeProfileNotFound, Message: fmt.Sprintf("Profile %q not found", profileID)}
	}
	rec.Allowed = allowed
	h.saveProfilesLocked()
	h.changed()
	view := h.profileViewLocked(rec)
	if c := h.clients[profileID]; c != nil && c.open() {
		h.pushProfileToClientLocked(c, view)
	}
	return view, nil
}

// SetDefaultProfile marks one profile as the default.
func (h *Hub) SetDefaultProfile(profileID string) (ProfileView, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ensureProfilesLoadedLocked()
	rec := h.profiles[profileID]
	if rec == nil {
		return ProfileView{}, &ProfileError{Code: CodeProfileNotFound, Message: fmt.Sprintf("Profile %q not found", profileID)}
	}
	for _, r := range h.profiles {
		r.IsDefault = r.ID == profileID
	}
	h.saveProfilesLocked()
	h.changed()
	view := h.profileViewLocked(rec)
	for id, c := range h.clients {
		if c.open() {
			if r := h.profiles[id]; r != nil {
				h.pushProfileToClientLocked(c, h.profileViewLocked(r))
			}
		}
	}
	return view, nil
}

// DisconnectProfile closes a specific profile's WebSocket without affecting other profiles.
func (h *Hub) DisconnectProfile(profileID string) error {
	h.mu.Lock()
	c := h.clients[profileID]
	if c == nil {
		h.mu.Unlock()
		return errors.New("Profile is not connected")
	}
	h.evictClientLocked(c, "Profile disconnected by user")
	h.mu.Unlock()
	c.closeAfterQueued(1000, "Disconnected by user")
	return nil
}

// SetSitePref sets or clears an optional host -> profileId routing preference.
func (h *Hub) SetSitePref(host, profileID string) (map[string]string, error) {
	host = strings.ToLower(strings.TrimSpace(host))
	if host == "" {
		return nil, errors.New("host is required")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.ensureProfilesLoadedLocked()
	if strings.TrimSpace(profileID) == "" {
		delete(h.sitePrefs, host)
	} else {
		if h.profiles[profileID] == nil {
			return nil, &ProfileError{Code: CodeProfileNotFound, Message: fmt.Sprintf("Profile %q not found", profileID)}
		}
		h.sitePrefs[host] = profileID
	}
	h.saveProfilesLocked()
	out := map[string]string{}
	for k, v := range h.sitePrefs {
		out[k] = v
	}
	return out, nil
}

// pushProfileToClientLocked sends the current profile state to its extension socket (h.mu held).
func (h *Hub) pushProfileToClientLocked(c *client, view ProfileView) {
	msg := jsonx.NewObject()
	msg.Set("type", "profile")
	msg.Set("profile", view.toJSON())
	c.send(jsonx.Marshal(msg))
}

func (h *Hub) profilesArrayLocked() []any {
	h.ensureProfilesLoadedLocked()
	recs := make([]*ProfileRecord, 0, len(h.profiles))
	for _, r := range h.profiles {
		recs = append(recs, r)
	}
	sort.Slice(recs, func(i, j int) bool {
		if recs[i].CreatedOrder != recs[j].CreatedOrder {
			return recs[i].CreatedOrder < recs[j].CreatedOrder
		}
		return recs[i].ID < recs[j].ID
	})
	arr := make([]any, 0, len(recs))
	for _, r := range recs {
		arr = append(arr, h.profileViewLocked(r).toJSON())
	}
	return arr
}

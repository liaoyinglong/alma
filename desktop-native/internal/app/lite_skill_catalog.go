package app

import (
	"encoding/json"
	"os"
	"slices"
	"strings"
	"time"

	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
)

// The authoritative backend filters its catalog; this is the final guard
// for a stale desktop cache or an older, still-running local sidecar.
// Generated names mirror the same canonical JSON as Go/Node; independent
// user/project/external skills are never blocked by their name.
func liteSkillInstalled(sk api.SKSkill) bool {
	if os.Getenv("ALMA_LITE") == "0" || sk.Source != "bundled" {
		return true
	}
	return !slices.Contains(liteExcludedSkillNames, strings.ToLower(strings.TrimSpace(sk.Name)))
}
func cmpSkillOffered(sk api.SKSkill) bool {
	if !sk.Enabled || !liteSkillInstalled(sk) {
		return false
	}
	if os.Getenv("ALMA_LITE") != "0" && sk.Source == "bundled" && slices.Contains(liteOptionalSkillNames, strings.ToLower(strings.TrimSpace(sk.Name))) {
		return sk.EnabledExplicit
	}
	return true
}
func liteInstalledSkills(list []api.SKSkill) []api.SKSkill {
	var out []api.SKSkill
	for _, sk := range list {
		if liteSkillInstalled(sk) {
			out = append(out, sk)
		}
	}
	return out
}
func (a *App) cmpOfferedSkillID(id string) bool {
	for _, sk := range a.cmp.skillList {
		if sk.ID == id {
			return cmpSkillOffered(sk)
		}
	}
	return false
}

// Avoid carrying known disabled/excluded selections through another pick,
// without clearing old IDs while a different workspace's list is loading.
func (a *App) cmpRemoveBlockedSkillIDs(sel cmpSel) cmpSel {
	if sel.auto || os.Getenv("ALMA_LITE") == "0" {
		return sel
	}
	blocked := map[string]bool{}
	for _, sk := range a.cmp.skillList {
		if !cmpSkillOffered(sk) {
			blocked[sk.ID] = true
		}
	}
	kept := []string{}
	for _, id := range sel.ids {
		if !blocked[id] {
			kept = append(kept, id)
		}
	}
	return cmpSel{ids: kept}
}
func cmpSkillSourceLabel(sk api.SKSkill) string {
	switch sk.Source {
	case "bundled":
		return i18n.T("chat.skillSourceAlma", "Alma Skill")
	case "personal":
		return i18n.T("chat.skillSourcePersonal", "Personal Skill")
	case "project":
		return i18n.T("chat.skillSourceProject", "Project Skill")
	default:
		return i18n.T("chat.skillSourceExternal", "External Skill")
	}
}

// Settings and its skill socket can change an item while the slash popover
// remains open. Update known rows immediately and make workspace caches
// reload; do not substitute a global refresh list for a project inventory.
func (a *App) cmpSkillEvent(ev api.Event) {
	switch ev.Type {
	case "skill_updated":
		var sk api.SKSkill
		if json.Unmarshal(ev.Data, &sk) == nil {
			a.cmpSkillChanged(sk.ID, &sk)
		}
	case "skill_deleted":
		var d struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(ev.Data, &d) == nil {
			a.cmpSkillChanged(d.ID, nil)
		}
	case "skills_refreshed":
		a.cmp.skillList = nil
		a.cmpInvalidateSkillCatalog()
	}
}
func (a *App) cmpInvalidateSkillCatalog() {
	a.cmp.listsGen++
	a.cmp.listsAt = time.Time{}
	a.cmp.listsBy = nil
	a.tk.slashGen++
}
func (a *App) cmpSkillChanged(id string, sk *api.SKSkill) {
	if id == "" {
		return
	}
	out := []api.SKSkill{}
	for _, old := range a.cmp.skillList {
		if old.ID != id {
			out = append(out, old)
			continue
		}
		if sk != nil && liteSkillInstalled(*sk) {
			out = append(out, *sk)
		}
	}
	a.cmp.skillList = out
	a.cmpInvalidateSkillCatalog()
}

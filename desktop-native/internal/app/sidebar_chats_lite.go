package app

import (
	"os"
	"strings"

	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
)

// A display alias only. Never send this alias to the server as workspaceId;
// retain the actual default workspace for new chats when one exists.
func (a *App) liteUnifiedChats() bool {
	return os.Getenv("ALMA_LITE") != "0" && !a.rcRemote() && (a.client == nil || !a.client.Remote)
}
func (a *App) liteChatsDefault() *api.Workspace {
	if !a.liteUnifiedChats() {
		return nil
	}
	for i := range a.sb.workspaces {
		w := &a.sb.workspaces[i]
		if sbProjChats(w) && !w.IsTemporary && !w.IsWorktree && !sbWsArchived(w) && !a.projectHidden(w.ID) {
			return w
		}
	}
	return nil
}
func (a *App) isLiteChatsProject(id string) bool {
	if !a.liteUnifiedChats() {
		return false
	}
	if id == sbUncat {
		return true
	}
	w := a.liteChatsDefault()
	return w != nil && w.ID == id
}
func (a *App) chatsLabel() string {
	if a.liteUnifiedChats() {
		return i18n.T("sidebar.project.chats", "Chats")
	}
	return mvUncatLabel()
}

// Existing default-id and Uncategorized scope preferences both map to the
// same visible group. Keep server and stored workspace IDs unchanged.
func (a *App) scopeProjectID(id string) string {
	if id == sbUncat {
		if w := a.liteChatsDefault(); w != nil {
			return w.ID
		}
	}
	return id
}
func (a *App) scopeProjectIDs(ids []string) []string {
	if !a.liteUnifiedChats() {
		return ids
	}
	out := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, id := range ids {
		id = a.scopeProjectID(id)
		if !seen[id] {
			out = append(out, id)
			seen[id] = true
		}
	}
	return out
}
func (a *App) scopeThreadProject(t *api.Thread) string {
	id := sbUncat
	if t != nil && t.WorkspaceID != nil && *t.WorkspaceID != "" && a.sbWorkspace(*t.WorkspaceID) != nil {
		id = a.ux39Root(*t.WorkspaceID)
	}
	return a.scopeProjectID(id)
}
func (a *App) chatsScopeMatch(q string) bool {
	return q == "" || strings.Contains(strings.ToLower(a.chatsLabel()), q) ||
		a.liteUnifiedChats() && strings.Contains(strings.ToLower(i18n.T("sidebar.project.uncategorized", "Uncategorized")), q)
}

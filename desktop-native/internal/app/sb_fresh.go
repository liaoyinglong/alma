package app

// An untouched new chat goes when it is left (X: @LeptonBit). A project's
// + (sbNewThreadIn) makes the thread on the server at once, so the
// project's run defaults are seeded, and a chat left without a word stayed
// in the list as an empty "New Chat". The window's New Chat makes nothing
// until the first send; this one now ends the same way: leaving it with no
// messages, no unsent text or attachments, no reply or send in flight, its
// title and star untouched and no split group around it, deletes it
// quietly. Anything typed or sent keeps it, as any other chat.

import (
	"encoding/json"
	"sort"
	"strings"

	"github.com/egoist/mygo/ui"

	"github.com/yetone/alma/desktop-native/internal/api"
)

// sbMarkFresh notes a thread made empty for the user to start in.
func (a *App) sbMarkFresh(id string) {
	if a.sb.fresh == nil {
		a.sb.fresh = map[string]bool{}
	}
	a.sb.fresh[id] = true
}

// sbFreshEmpty reports whether id is still as it was made.
func (a *App) sbFreshEmpty(id string) bool {
	ts := a.states[id]
	if ts == nil || ts.data == nil || len(ts.data.Messages) > 0 || ts.fetching > 0 {
		return false
	}
	if a.generating[id] || a.sbHasDraft(id) || strings.TrimSpace(a.draft[id]) != "" {
		return false
	}
	if len(a.cmp.atts[id]) > 0 || len(a.cmp.queue[id]) > 0 || a.cmp.held[id] != "" {
		return false
	}
	t := a.threadByID(id)
	if t == nil || t.IsFavorited || t.Title != api.NewThreadTitle {
		return false
	}
	a.cvSplitLoad()
	return cvSplitTreeOf(a.cvs.trees, id) == nil
}

// sbLeaveFresh runs as the window goes from prev to next.
func (a *App) sbLeaveFresh(prev, next string) {
	if prev == "" || prev == next || !a.sb.fresh[prev] {
		return
	}
	if ts := a.states[prev]; ts != nil && ts.data != nil && len(ts.data.Messages) > 0 {
		delete(a.sb.fresh, prev) // used: an ordinary chat from now on
		return
	}
	if a.liteUnifiedChats() {
		// This database may be shared with Alma/phone/VS Code. Never delete a
		// row merely because the local composer was empty when we left it.
		a.sbTouch()
		return
	}
	if !a.sbFreshEmpty(prev) {
		return
	}
	delete(a.sb.fresh, prev)
	if a.sb.glideIn != nil {
		// Asked from inside a sidebar ui.List click callback: mutating
		// a.threads mid-frame shifts every later row and group header index.
		a.sb.freshGone = append(a.sb.freshGone, prev)
		return
	}
	a.sbFinishLeaveFresh(prev)
}

func (a *App) sbFinishLeaveFresh(id string) {
	a.removeThread(id)
	a.uxDraftForget(id)
	a.sbTouch()
	c := a.client
	if c == nil {
		return
	}
	go func() { _ = c.DeleteThread(a.ctx, id) }()
}

func (a *App) sbFlushFreshGone(c *ui.Context) {
	if len(a.sb.freshGone) == 0 {
		return
	}
	q := a.sb.freshGone
	a.sb.freshGone = nil
	for _, id := range q {
		a.sbFinishLeaveFresh(id)
	}
	if c != nil {
		c.AnimationFrame()
	}
}

// A safe local candidate must still be an ordinary New Chat. Drafts are
// device-local, so an unknown historical blank is never selected on New.
func (a *App) sbBlankLocal(t *api.Thread) bool {
	if t == nil || t.ID == a.sb.pers.lite.id || t.Title != api.NewThreadTitle || t.IsGenerating || t.IsFavorited ||
		t.IsFavoritePinned || t.FavoritePinnedOrder != nil || t.SidebarPinSlot != nil ||
		t.IsIncognito || t.EnableArtifacts || t.ParentThreadID != nil || t.PromptAppID != nil ||
		t.ArtifactWorkspaceID != nil || a.unread[t.ID] || a.generating[t.ID] ||
		a.sbHasDraft(t.ID) || strings.TrimSpace(a.draft[t.ID]) != "" ||
		len(a.cmp.atts[t.ID]) > 0 || len(a.cmp.queue[t.ID]) > 0 ||
		len(a.cmp.picks[t.ID]) > 0 || a.cmp.held[t.ID] != "" || a.cmp.flushing[t.ID] {
		return false
	}
	if ts := a.states[t.ID]; ts != nil && (ts.fetching > 0 && !t.BlankChat ||
		ts.data != nil && (len(ts.data.Messages) > 0 || ts.data.MessagesTotal != nil && *ts.data.MessagesTotal > 0)) {
		return false
	}
	for _, raw := range []json.RawMessage{t.Tools, t.SkillIDs} {
		if len(raw) > 0 && string(raw) != "null" {
			return false
		}
	}
	// Full thread reads and WS updates may carry benign empty bookkeeping.
	// Unknown metadata can mean an archive, group, goal, or other intent.
	if len(t.Metadata) > 0 && string(t.Metadata) != "null" {
		var m map[string]json.RawMessage
		if json.Unmarshal(t.Metadata, &m) != nil {
			return false
		}
		for k, v := range m {
			switch k {
			case "_activePathRebuilt":
				// The real Go and Node detail readers normalize old paths
				// even for a chat that has no message rows.
				if string(v) != "true" && string(v) != "false" {
					return false
				}
			case "activePath":
				var path []string
				if json.Unmarshal(v, &path) != nil || len(path) > 0 || string(v) == "null" {
					return false
				}
			case "savedTails":
				var tails map[string]any
				if json.Unmarshal(v, &tails) != nil || tails == nil || len(tails) > 0 {
					return false
				}
			case "chronology":
				var c map[string]any
				if json.Unmarshal(v, &c) != nil || c == nil {
					return false
				}
				for k, v := range c {
					if !((k == "firstUserMessageAt" || k == "lastUserMessageAt") && v == nil || k == "coverage" && v == "active-path") {
						return false
					}
				}
			default:
				return false
			}
		}
	}
	if a.msgPend != nil {
		for _, approval := range a.msgPend.approvals {
			if approval.ThreadID == t.ID {
				return false
			}
		}
	}
	a.cvSplitLoad()
	return cvSplitTreeOf(a.cvs.trees, t.ID) == nil
}

func sbBlankWorkspace(t *api.Thread) string {
	if t != nil && t.WorkspaceID != nil {
		return *t.WorkspaceID
	}
	return ""
}

func (a *App) sbHideBlank(t *api.Thread) bool {
	return a.liteUnifiedChats() && t.ID != a.current &&
		(t.BlankChat || a.sb.fresh[t.ID] && t.CreatedAt == t.UpdatedAt && a.sbFreshEmpty(t.ID)) && a.sbBlankLocal(t)
}

func (a *App) sbBlankCandidate(wsID string) *api.Thread {
	if !a.liteUnifiedChats() {
		return nil
	}
	if t := a.threadByID(a.current); t != nil && sbBlankWorkspace(t) == wsID &&
		a.sbBlankLocal(t) && (t.BlankChat || a.sb.fresh[t.ID] && t.CreatedAt == t.UpdatedAt && a.sbFreshEmpty(t.ID)) {
		return t
	}
	var ids []string
	for id := range a.sb.fresh {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if t := a.threadByID(id); t != nil && sbBlankWorkspace(t) == wsID && a.sbBlankLocal(t) &&
			(t.BlankChat || t.CreatedAt == t.UpdatedAt && a.sbFreshEmpty(id)) {
			return t
		}
	}
	return nil
}

// A message event can arrive even for an unopened (and now hidden) row.
func (a *App) sbBlankUsed(id string) {
	if t := a.threadByID(id); t != nil && t.BlankChat {
		t.BlankChat = false
		a.sbTouch()
	}
	delete(a.sb.fresh, id)
}

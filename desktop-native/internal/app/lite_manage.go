package app

import (
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

type liteManagePanel struct {
	client                            *api.Client
	pres                              presence
	data                              api.LiteManagement
	page, draft, count, hours, notice string
	settings                          api.LiteSettings
	busy, conflict                    bool
}

func liteManageTitle() string { return i18n.T("liteManage.title", "Manage main chat") }

func (a *App) liteManageable(id string) bool {
	m := &a.sb.pers.lite
	return id != "" && a.liteUnifiedChats() && m.ready && m.id == id && !a.goneThreads[id]
}

func (a *App) openLiteManage(id string) {
	if !a.liteManageable(id) || a.client == nil {
		return
	}
	s := &liteManagePanel{client: a.client, data: api.LiteManagement{ThreadID: id}}
	a.sb.litePanel = s
	a.liteRequest(s, "")
}

func (s *liteManagePanel) enter(page string) {
	s.page, s.notice, s.draft = page, "", ""
	switch page {
	case "rotate":
		s.draft = s.data.Preview
	case "memory":
		s.draft = s.data.Memory
	case "settings":
		s.settings = s.data.Settings
		s.count = strconv.Itoa(s.settings.Compactions)
		s.hours = strconv.Itoa(s.settings.IdleHours)
	}
}

func (a *App) liteCurrent(s *liteManagePanel) bool {
	return a.sb.litePanel == s && s.client == a.client && a.liteManageable(s.data.ThreadID)
}

func (a *App) liteRequest(s *liteManagePanel, action string) {
	id := s.data.ThreadID
	if !a.liteCurrent(s) || s.busy || action != "" && (s.conflict || s.data.Revision == "" || a.sb.pers.lite.saving) {
		return
	}
	change := api.LiteChange{ThreadID: id, Revision: s.data.Revision, Action: action}
	model := a.pickModelFor(id)
	switch action {
	case "":
		a.fetchContextUsage(id, model)
	case "rotate":
		if a.sbBusy(id) || strings.TrimSpace(s.draft) == "" {
			return
		}
		change.Summary = s.draft
	case "memory":
		memory := s.draft
		change.Memory = &memory
	case "settings":
		settings := s.settings
		n, err := strconv.Atoi(strings.TrimSpace(s.count))
		h, errH := strconv.Atoi(strings.TrimSpace(s.hours))
		if err != nil || errH != nil || n < 1 || h < 1 {
			s.notice = i18n.T("liteManage.invalid", "Enter positive whole numbers.")
			return
		}
		settings.Compactions, settings.IdleHours = n, h
		change.Settings = &settings
	case "dream":
		if s.draft != s.data.Memory {
			return
		}
	case "compact":
		if a.sbBusy(id) {
			return
		}
		if a.cmp.compacting == nil {
			a.cmp.compacting = map[string]bool{}
		}
		a.cmp.compacting[id] = true
	default:
		return
	}
	s.busy, s.notice = true, ""
	go func() {
		var out api.LiteManagement
		var err error
		if action == "compact" {
			var res *api.CVCompactResult
			res, err = s.client.CVCompact(a.ctx, id, model)
			if err == nil && !res.Success {
				switch {
				case res.Code == "nothing_to_compact":
					err = errors.New(i18n.T("chat.contextUsage.nothingToCompact", "Nothing left to compact"))
				case res.Error != "":
					err = errors.New(res.Error)
				default:
					err = errors.New(i18n.T("chat.contextUsage.compactFailed", "Compaction failed"))
				}
			}
		} else {
			out, err = s.client.ManageLiteChat(a.ctx, change)
		}
		a.update(func() {
			if s.client != a.client {
				return
			}
			if action == "compact" {
				delete(a.cmp.compacting, id)
				a.cmpTurnFinished(id)
			}
			if err == nil && (action == "rotate" || action == "compact") && !a.goneThreads[id] {
				a.fetchThread(id)
				// An open panel reloads usage with the new revision after compaction.
				if action == "rotate" || !a.liteCurrent(s) {
					a.fetchContextUsage(id, model)
				}
			}
			if !a.liteCurrent(s) {
				return
			}
			s.busy = false
			if err != nil {
				var ae *api.Error
				if errors.As(err, &ae) && ae.Status == http.StatusConflict {
					s.conflict = true
				} else {
					s.notice = err.Error()
				}
				return
			}
			if action == "compact" {
				s.data.Revision = ""
				a.liteRequest(s, "")
				return
			}
			s.data, s.conflict = out, false
			if action == "dream" || action == "memory" {
				s.enter("memory")
			} else {
				s.enter("")
			}
			if action != "" {
				s.notice = i18n.T("common.success", "Success")
			}
		})
	}()
}

func (a *App) liteManageDialog(c *ui.Context, p *theme.Palette) {
	s := a.sb.litePanel
	if s == nil {
		return
	}
	if !a.liteCurrent(s) {
		a.sb.litePanel = nil
		return
	}
	close := func() { a.sb.litePanel = nil }
	T := i18n.T
	projectPickPanel(c, p, "lite-management", true, &s.pres, 446, close, func() {
		ui.Row(c).Padding(12, 16).Gap(8).AlignItems(ui.Center).Shrink(0).Children(func() {
			ui.Text(c, liteManageTitle()).FontSize(14).FontWeight(600).TextColor(p.Foreground).Grow(1).MinWidth(0)
			if sButton(c.Key("reload"), p, btnOutlineSm, T("common.refresh", "Refresh"), s.busy).Clicked() {
				a.liteRequest(s, "")
			}
			if pjIconBtn(c.Key("close"), p, sbIX, 14, T("common.close", "Close"), false).Clicked() {
				close()
			}
		})
		ui.Scroll(c.Key("lite-body-" + s.page)).Grow(1).MinHeight(0).Children(func() {
			ui.Column(c).Padding(4, 16, 16, 16).Gap(12).Children(func() {
				if s.busy {
					pjCaption(c, p, T("common.working", "Working…"))
					return
				}
				if s.conflict {
					ui.Text(c, T("liteManage.conflict", "The main chat changed. Copy any edits before refreshing.")).TextColor(p.Destructive).FontSize(13)
				}
				if s.notice != "" {
					ui.Text(c, s.notice).TextColor(p.Foreground).FontSize(13)
				}
				if s.data.Revision == "" {
					return
				}
				a.liteManageBody(c, p, s)
			})
		})
	})
}

func (a *App) liteManageBody(c *ui.Context, p *theme.Palette, s *liteManagePanel) {
	T := i18n.T
	id := s.data.ThreadID
	locked := s.conflict || a.sb.pers.lite.saving
	busy := a.sbBusy(id)
	local := T("liteManage.local", "Memory is organized locally. Saved notes can be sent to the model in future main chat messages.")
	labels := map[string]string{
		"rotate": T("liteManage.preview", "Preview handoff"), "history": T("liteManage.history", "Session history"),
		"memory": T("liteManage.memory", "Memory"), "settings": T("liteManage.settings", "Settings"),
	}
	text := func(label string) { ui.Text(c, label).FontSize(13).TextColor(p.Foreground).LineHeight(1.45) }
	button := func(key, label string, v btnVariant, disabled bool) bool {
		return sButton(c.Key(key), p, v, label, disabled).Clicked() && !disabled
	}
	page := s.page
	if page != "" {
		ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
			back := T("common.cancel", "Cancel")
			if page == "history" {
				back = T("common.back", "Back")
			}
			if button("back", back, btnGhost, false) {
				s.enter("")
			}
			text(labels[page])
		})
	}
	switch page {
	case "":
		text(T("liteManage.status", "Session {{session}} · Compactions {{count}}", "session", s.data.Session, "count", s.data.Compactions))
		usage := "—"
		if u := a.ctxUsage[id]; u != nil && u.ContextWindow > 0 {
			usage = fmt.Sprintf("%.1f%%  ·  %s / %s", u.UsagePercent, cvGroup(u.TotalTokens), cvGroup(u.ContextWindow))
		}
		text(T("chat.contextUsage.title", "Context Usage") + "   " + usage)
		if button("compact", T("chat.contextUsage.compactNow", "Compact now"), btnOutline, locked || busy) {
			a.liteRequest(s, "compact")
		}
		for _, key := range []string{"rotate", "history", "memory", "settings"} {
			style := btnOutline
			if key == "rotate" {
				style = btnPrimary
			}
			if button(key, labels[key], style, false) {
				s.enter(key)
			}
		}
	case "history":
		if len(s.data.History) == 0 {
			pjCaption(c, p, T("common.noData", "No data"))
		}
		for _, entry := range s.data.History {
			at := entry.At
			if t, err := time.Parse(time.RFC3339, at); err == nil {
				at = t.Local().Format("2006-01-02 15:04")
			}
			pjCaption(c, p, at)
			text(entry.Summary)
		}
	case "rotate", "memory":
		if page == "memory" {
			text(local)
		}
		g3Field(ui.TextAreaBase(c.Key(page), &s.draft).Lines(7, 10).Padding(8), p, labels[page]).Label(labels[page])
		if page == "rotate" {
			if button("confirm", T("liteManage.confirm", "Start next session"), btnPrimary, locked || busy || strings.TrimSpace(s.draft) == "") {
				a.liteRequest(s, "rotate")
			}
		} else {
			dirty := s.draft != s.data.Memory
			if button("save", T("common.save", "Save"), btnPrimary, locked || !dirty) {
				a.liteRequest(s, "memory")
			}
			if button("dream", T("liteManage.dream", "Organize now"), btnOutline, locked || dirty) {
				a.liteRequest(s, "dream")
			}
		}
	case "settings":
		if sSwitchRow(c.Key("auto"), p, T("liteManage.auto", "Automatic session rotation"), "", s.settings.Enabled, locked) {
			s.settings.Enabled = !s.settings.Enabled
		}
		field := func(key, label string, value *string) {
			ui.Row(c.Key(key)).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, label).FontSize(13).TextColor(p.Foreground).Grow(1).MinWidth(0)
				g3Input(c.Key("value"), p, value, "").Width(72).Label(label)
			})
		}
		field("count", T("liteManage.count", "Compactions before rotation"), &s.count)
		field("idle", T("liteManage.idle", "Idle hours before rotation"), &s.hours)
		if sSwitchRow(c.Key("dreaming"), p, T("liteManage.dreaming", "Organize memory automatically"), local, s.settings.Dreaming, locked) {
			s.settings.Dreaming = !s.settings.Dreaming
		}
		if button("save", T("common.save", "Save"), btnPrimary, locked) {
			a.liteRequest(s, "settings")
		}
	}
}

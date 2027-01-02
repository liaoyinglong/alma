package app

import (
	"context"
	"errors"
	"runtime"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/yetone/alma/desktop-native/internal/api"
	"github.com/yetone/alma/desktop-native/internal/i18n"
	"github.com/yetone/alma/desktop-native/internal/theme"
)

const dejaAnchor = "settings-general-deja-history"

type dejaSettingsState struct {
	client               *api.Client
	status               api.DejaHistoryStatus
	busy, loaded, failed bool
	refreshAt            time.Time
	notice               api.DejaActionError
}

func (a *App) dejaSettingsLocal() bool {
	return desktopCompiledLite && runtime.GOOS != "js" && a.ux59Local() && a.client.CanManageDejaHistory()
}

func (a *App) dejaRequest(st *dejaSettingsState, action string) {
	if st.busy || !a.dejaSettingsLocal() {
		return
	}
	client := a.client
	st.busy = true
	ctx := a.ctx
	if ctx == nil {
		ctx = context.Background()
	}
	go func() {
		result, err := client.DejaHistory(ctx, action)
		a.update(func() {
			if st.client != client {
				return
			}
			st.busy = false
			st.loaded = true
			st.notice = ""
			if errors.As(err, &st.notice) {
				st.failed = false
				// An action rejected before it was queued must not be retried as a different action.
				// Keep the original controls and surface only a translated, allowlisted error.
				st.refreshAt = time.Now().Add(15 * time.Second)
				if st.notice == "missing_deja" {
					st.status.Available = false
				}
				return
			}
			st.failed = err != nil
			if err != nil {
				return
			}
			st.status = result
			st.refreshAt = time.Now().Add(15 * time.Second)
			if result.Busy || (result.BackfillPending && result.Error == "") {
				st.refreshAt = time.Now().Add(time.Second)
				// Invalidate once, then poll only if this section is still presented.
				time.AfterFunc(time.Second, func() {
					if ctx.Err() == nil {
						a.update(func() {})
					}
				})
			}
		})
	}()
}

func dejaStatusLine(s api.DejaHistoryStatus) string {
	T := i18n.T
	switch {
	case s.Error == "missing_deja" || !s.Available:
		return T("dejaHistory.noCLI", "Install Deja locally and make the deja command available to the server.")
	case s.Error == "history_changed":
		return T("dejaHistory.changed", "History changed. Automatic sync is paused. Import history or turn sync on again.")
	case s.Error == "history_unavailable":
		return T("dejaHistory.noHistory", "Couldn’t read chat history. Your place was saved.")
	case s.Error == "checkpoint_failed":
		return T("dejaHistory.noCheckpoint", "Couldn’t save progress. Retrying won’t duplicate unchanged records.")
	case s.Error != "":
		return T("dejaHistory.failed", "Import failed. Retry to resume.")
	case s.Busy || s.BackfillPending:
		return T("dejaHistory.running", "Importing in the background…")
	case s.LastSuccess != "":
		stamp, e := time.Parse(time.RFC3339Nano, s.LastSuccess)
		if e != nil {
			return T("dejaHistory.done", "Import complete.")
		}
		return T("dejaHistory.stats", "Last import {{time}} · {{records}} text records submitted · {{skipped}} candidate turns skipped", "time", stamp.Local().Format("2006-01-02 15:04"), "records", s.Processed, "skipped", s.Skipped)
	default:
		return ""
	}
}

func (a *App) settingsDejaHistory(c *ui.Context, p *theme.Palette) {
	if !a.dejaSettingsLocal() || sCap != nil {
		return
	}
	st := pageState[dejaSettingsState](&a.sw, "deja-history")
	if st.client != a.client {
		*st = dejaSettingsState{client: a.client}
	}
	if !st.loaded || (!st.failed && time.Now().After(st.refreshAt)) {
		a.dejaRequest(st, "")
	}
	T := i18n.T
	s := st.status
	title := T("dejaHistory.title", "Deja history search")
	a2Mark(c, p, dejaAnchor, sGroup(c.Key("deja-history"), p, title, func() {
		if !st.loaded {
			sLoadingRow(c, p)
			return
		}
		if st.failed {
			sRowOf(c, p, sRowSpec{title: T("dejaHistory.unavailable", "Integration unavailable"), desc: T("dejaHistory.server", "Use a local D-Alma server that supports Deja history."), control: func() {
				if sButton(c.Key("check"), p, btnOutlineSm, T("dejaHistory.check", "Check again"), st.busy).Clicked() && !st.busy {
					a.dejaRequest(st, "")
				}
			}})
			return
		}
		if sSwitchRow(c.Key("future"), p, T("dejaHistory.future", "Sync new turns"), T("dejaHistory.futureDesc", "After each completed built-in Agent turn. Turning this on does not import older chats."), s.Enabled, st.busy || (!s.Available && !s.Enabled)) {
			if s.Enabled {
				a.dejaRequest(st, "disable")
			} else {
				a.dejaRequest(st, "enable")
			}
		}
		sRowOf(c.Key("backfill"), p, sRowSpec{title: T("dejaHistory.history", "Existing conversations"), desc: T("dejaHistory.privacy", "Copies eligible chat text into local Deja search. Private, ACP and unattributed turns are skipped. Later edits or deletions in Alma do not remove indexed text."), control: func() {
			label := T("dejaHistory.import", "Import history")
			action := "backfill"
			disabled := st.busy || s.Busy
			if !s.Available {
				label = T("dejaHistory.check", "Check again")
				action = ""
			} else if s.Error != "" && s.Error != "history_changed" && (s.Enabled || s.BackfillPending) {
				label = T("dejaHistory.retry", "Retry")
				action = "retry"
			}
			if sButton(c.Key("action"), p, btnOutlineSm, label, disabled).Clicked() && !disabled {
				a.dejaRequest(st, action)
			}
		}})
		msg := dejaStatusLine(s)
		if st.notice != "" {
			switch st.notice {
			case "busy":
				msg = T("dejaHistory.busy", "Another import is running. Check again shortly.")
			case "nothing_pending":
				msg = T("dejaHistory.noPending", "There is no pending import to retry.")
			default:
				msg = dejaStatusLine(api.DejaHistoryStatus{Available: true, Error: string(st.notice)})
			}
		}
		if msg != "" {
			sRowOf(c.Key("status"), p, sRowSpec{title: msg})
		}
	}))
}

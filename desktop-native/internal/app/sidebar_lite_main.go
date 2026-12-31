package app

import (
	"errors"
	"net/http"

	"github.com/yetone/alma/desktop-native/internal/api"
)

// Keep Lite's binding separate from the personal agent, its disk cache and
// features (Today, routines, past conversations) that use the agent's id.
type liteMainChat struct {
	id                            string
	ready, asked, reading, saving bool
}

func (a *App) liteMainFetch() {
	s := &a.sb.pers
	m := &s.lite
	client := a.client
	if client == nil || !a.connected || m.reading || m.saving || m.asked && !s.stale {
		return
	}
	m.asked, m.reading, s.stale = true, true, false
	go func() {
		id, err := client.LiteMainChat(a.ctx)
		a.update(func() {
			m.reading = false
			if client != a.client || s.stale || !a.liteUnifiedChats() {
				return
			}
			if err != nil {
				var ae *api.Error
				if !errors.As(err, &ae) || ae.Status != http.StatusNotFound {
					a.persRetryLater()
				}
				return
			}
			if a.goneThreads[id] {
				id = ""
			}
			s.retry = 0
			m.id, m.ready = id, true
			a.sbTouch()
		})
	}()
}

// Only explicit actions write. An empty card opens the returned thread via
// normal navigation so even a reused chat loads its existing history.
func (a *App) liteMainSet(id string) {
	m := &a.sb.pers.lite
	client := a.client
	if client == nil || !a.liteUnifiedChats() || !m.ready || m.saving || m.reading || id == "" && m.id != "" {
		return
	}
	m.saving = true
	route := a.cvRoute()
	go func() {
		bound, err := client.SetLiteMainChat(a.ctx, id)
		a.update(func() {
			m.saving = false
			if client != a.client || !a.liteUnifiedChats() {
				return
			}
			if err != nil {
				a.showError(err.Error())
				return
			}
			if a.goneThreads[bound] {
				a.sb.pers.stale = true
				return
			}
			m.id = bound
			a.sbTouch()
			if id == "" && route == a.cvRoute() {
				a.ux21OpenRow(bound)
			}
		})
	}()
}

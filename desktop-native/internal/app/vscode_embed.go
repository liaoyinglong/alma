package app

import (
	"encoding/base64"
	"encoding/json"
	"strings"
)

// Enabled exclusively by the WASM entry point in the extension's private
// embedded page. The ordinary desktop and standalone Web UI keep their shell.
var vscodeEmbedded bool
var vscodeHostEvent func(kind, thread, value string)

func (a *App) EnableVSCodeEmbed(event func(kind, thread, value string)) {
	vscodeEmbedded = true
	vscodeHostEvent = event
}

func (a *App) vscodeOpen(kind, value string) bool {
	if !vscodeEmbedded || vscodeHostEvent == nil {
		return false
	}
	vscodeHostEvent(kind, a.current, value)
	return true
}

// VSCodeCommand works on the UI thread and acknowledges the precise draft
// target. A review insertion never submits or replaces a user's existing text.
func (a *App) VSCodeCommand(kind, thread, value string, done func(bool)) {
	a.update(func() {
		if !vscodeEmbedded {
			done(false)
			return
		}
		switch kind {
		case "open":
			if thread == "" {
				done(false)
				return
			}
			a.openThread(thread)
			done(true)
		case "image":
			if thread == "" || a.current != thread || a.client == nil || len(value) > 16*1024*1024 {
				done(false)
				return
			}
			var im struct{ Name, MediaType, Base64 string }
			if json.Unmarshal([]byte(value), &im) != nil || !cmpBitmap(im.MediaType) {
				done(false)
				return
			}
			data, err := base64.StdEncoding.DecodeString(im.Base64)
			if err != nil || len(data) > 10*1024*1024 || len(data) == 0 {
				done(false)
				return
			}
			a.cmpInit()
			a.cmpAddImage(thread, im.Name, data, im.MediaType, int64(len(data)))
			done(true)
		case "draft":
			if thread == "" || a.current != thread || strings.TrimSpace(value) == "" || len(value) > 128*1024 {
				done(false)
				return
			}
			a.cmpInit()
			d := a.draft[thread]
			if d != "" {
				d += "\n\n"
			}
			a.draft[thread] = d + value
			a.n1NewChatDraftSave(thread, a.draft[thread])
			a.ux13Focus(thread, a.draft[thread])
			done(true)
		default:
			done(false)
		}
	})
}

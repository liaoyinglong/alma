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

// Edits contain exact old/new excerpts; the source API doesn't promise file
// offsets. Writes may contain a previous recorded Write, not necessarily Git
// HEAD. Keep that distinction in the native editor and review labels.
func (a *App) vscodeToolDiff(ch *artDiffChange) bool {
	if ch == nil {
		return false
	}
	payload := struct {
		Path    string  `json:"path"`
		Before  *string `json:"before"`
		After   string  `json:"after"`
		Excerpt bool    `json:"excerpt"`
	}{Path: ch.FilePath}
	if ch.Type == "edit" {
		payload.Before = &ch.OldString
		payload.After = ch.NewString
		payload.Excerpt = true
	} else {
		payload.Before = ch.PreviousContent
		payload.After = ch.Content
	}
	if len(payload.After) > 512*1024 || (payload.Before != nil && len(*payload.Before) > 512*1024) {
		a.showError("Recorded tool change is too large to open in VS Code")
		return false
	}
	b, err := json.Marshal(payload)
	if err != nil {
		return false
	}
	return a.vscodeOpen("toolDiff", string(b))
}

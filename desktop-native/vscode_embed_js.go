//go:build js

package main

import (
	"strings"
	"syscall/js"

	"github.com/yetone/alma/desktop-native/internal/app"
)

// The extension inserts this bridge only into its private local iframe.
// The bridge is not present in ordinary standalone Alma Web.
func bindVSCode(a *app.App, origin string, bridge js.Value) string {
	prefix := bridge.Get("prefix").String()
	if !strings.HasPrefix(prefix, "/session/") || !strings.HasSuffix(prefix, "/") {
		return origin
	}
	send := func(kind, thread, value string) {
		bridge.Call("emit", map[string]any{"kind": kind, "threadId": thread, "value": value})
	}
	a.EnableVSCodeEmbed(send)
	receiver := js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) != 1 || args[0].Type() != js.TypeObject {
			return nil
		}
		m := args[0]
		id, kind, thread, value := m.Get("id").String(), m.Get("kind").String(), m.Get("threadId").String(), m.Get("value").String()
		a.VSCodeCommand(kind, thread, value, func(ok bool) {
			bridge.Call("emit", map[string]any{"kind": "ack", "id": id, "ok": ok})
		})
		return nil
	})
	bridge.Call("register", receiver)
	if bridge.Get("base").Type() == js.TypeString && bridge.Get("base").String() == "https://alma.invalid/session/direct" {
		return bridge.Get("base").String()
	}
	return origin + strings.TrimSuffix(prefix, "/")
}

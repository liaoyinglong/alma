//go:build js

package web

import (
	"syscall/js"
	"testing"
)

func TestPassiveNotificationReturnsBeforeDispatch(t *testing.T) {
	b := New()
	var order []int
	// Model an event dispatched synchronously by JavaScript during a Go
	// focus/layout call. This callback must return without a running main loop.
	cb := js.FuncOf(func(js.Value, []js.Value) any {
		b.postNotify(func() { order = append(order, 1) })
		b.postNotify(func() { order = append(order, 2) })
		return nil
	})
	cb.Invoke()
	cb.Release()
	if len(order) != 0 {
		t.Fatal("passive notification ran inline")
	}
	b.drainNotifications()
	if len(order) != 2 || order[0] != 1 || order[1] != 2 {
		t.Fatalf("unexpected order %v", order)
	}
}

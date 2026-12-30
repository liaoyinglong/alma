//go:build js

package text

import (
	"syscall/js"
	"testing"
	"time"
)

// Exercise the real canvas register path using a browser-shaped FontFace
// whose Promise either resolves or rejects. No JS Function constructor/eval
// is needed; a rejection must be consumed instead of escaping to the runtime.
func TestRegisterFontSettlesWithoutEval(t *testing.T) {
	g := js.Global()
	oldDoc, oldFace := g.Get("document"), g.Get("FontFace")
	defer func() { g.Set("document", oldDoc); g.Set("FontFace", oldFace) }()
	for _, reject := range []bool{false, true} {
		t.Run(map[bool]string{false: "fulfilled", true: "rejected"}[reject], func(t *testing.T) {
			added, loaded := 0, 0
			add := js.FuncOf(func(js.Value, []js.Value) any { added++; return nil })
			load := js.FuncOf(func(js.Value, []js.Value) any {
				loaded++
				if reject {
					return g.Get("Promise").Call("reject", "invalid font fixture")
				}
				return g.Get("Promise").Call("resolve", nil)
			})
			constructor := js.FuncOf(func(js.Value, []js.Value) any { return map[string]any{"load": load} })
			defer add.Release()
			defer load.Release()
			defer constructor.Release()
			g.Set("document", map[string]any{"fonts": map[string]any{"add": add}})
			g.Set("FontFace", constructor)
			e := &canvasEngine{}
			if err := e.register([]byte{0, 1, 2}, "Fixture"); err != nil {
				t.Fatal(err)
			}
			// Yield to the JS event loop, allowing either Promise settlement.
			time.Sleep(5 * time.Millisecond)
			if added != 1 || loaded != 1 {
				t.Fatalf("added %d loaded %d", added, loaded)
			}
		})
	}
}

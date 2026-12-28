//go:build js

package serverproject

import "syscall/js"

// OnPage calls visible when the page comes to the front of its window or leaves it, also
// for good, and focused when the person comes back to the window. Both run on the page's
// event loop: they must not wait for anything.
func OnPage(visible func(bool), focused func()) {
	doc, win := js.Global().Get("document"), js.Global()
	if doc.IsUndefined() {
		return
	}
	on := func(target js.Value, event string, fn func()) {
		target.Call("addEventListener", event, js.FuncOf(func(js.Value, []js.Value) any {
			fn()
			return nil
		}))
	}
	on(doc, "visibilitychange", func() { visible(doc.Get("visibilityState").String() != "hidden") })
	on(win, "pagehide", func() { visible(false) })
	on(win, "pageshow", func() { visible(true) })
	on(win, "focus", focused)
}

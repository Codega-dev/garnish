package osclipboard

import (
	"syscall/js"

	"github.com/ricochet2200/glimmer/clipboard"
)

// browserClipboard is the system's clipboard as a page may use it. A page cannot
// read it when it likes: the browser hands over what is in it as the person pastes.
// So the paste key is held back until that has happened, and only then goes to the
// application, which finds the content here. What the application puts in goes to the
// system's clipboard too.
type browserClipboard struct {
	text  string
	html  string // the formatted form of text, "" for none
	image []byte
}

func (c *browserClipboard) Get() (string, error) { return c.text, nil }

// Set keeps s and gives it to the browser, which refuses outside https and
// localhost. Then copying works inside the page only.
func (c *browserClipboard) Set(s string) error {
	c.text, c.html, c.image = s, "", nil
	if nav := js.Global().Get("navigator").Get("clipboard"); nav.Truthy() {
		nav.Call("writeText", s).Call("catch", ignore)
	}
	return nil
}

// GetHTML implements clipboard.HTMLReader.
func (c *browserClipboard) GetHTML() (string, bool) { return c.html, c.html != "" }

// SetHTML implements clipboard.HTMLWriter. A browser that takes no formatted text, or
// refuses it, gets the text.
func (c *browserClipboard) SetHTML(text, html string) error {
	item, nav := js.Global().Get("ClipboardItem"), js.Global().Get("navigator").Get("clipboard")
	if !item.Truthy() || !nav.Truthy() || !nav.Get("write").Truthy() {
		err := c.Set(text)
		c.html = html
		return err
	}
	c.text, c.html, c.image = text, html, nil
	blob := func(kind, s string) js.Value {
		return js.Global().Get("Blob").New([]any{s}, map[string]any{"type": kind})
	}
	var refused js.Func
	refused = js.FuncOf(func(js.Value, []js.Value) any {
		if c.text == text {
			nav.Call("writeText", text).Call("catch", ignore)
		}
		return nil
	})
	var done js.Func
	done = js.FuncOf(func(js.Value, []js.Value) any { refused.Release(); done.Release(); return nil })
	nav.Call("write", []any{item.New(map[string]any{"text/plain": blob("text/plain", text), "text/html": blob("text/html", html)})}).
		Call("catch", refused).Call("finally", done)
	return nil
}

// GetImage implements clipboard.ImageReader.
func (c *browserClipboard) GetImage() ([]byte, string, bool) {
	return c.image, "png", len(c.image) > 0
}

var ignore = js.FuncOf(func(js.Value, []js.Value) any { return nil })

// Install makes the browser's clipboard glimmer's. Call it once, before the window
// opens.
func Install() {
	c := &browserClipboard{}
	clipboard.SetClipboardAPI(c)
	window := js.Global().Get("window")
	var held js.Value // the event of the paste key, while the browser pastes
	send := func(kind string, e js.Value) {
		e.Get("target").Call("dispatchEvent", js.Global().Get("KeyboardEvent").New(kind, map[string]any{
			"key": e.Get("key"), "code": e.Get("code"), "ctrlKey": e.Get("ctrlKey"), "metaKey": e.Get("metaKey"),
			"shiftKey": e.Get("shiftKey"), "altKey": e.Get("altKey"), "bubbles": true, "cancelable": true,
		}))
	}
	// release presses the key in the application. It lets go of it too: the person may
	// have done so meanwhile, and a browser on macOS does not say while Cmd is down.
	release := func() {
		e := held
		if e.IsUndefined() {
			return
		}
		held = js.Undefined()
		send("keydown", e)
		var up js.Func
		up = js.FuncOf(func(js.Value, []js.Value) any { up.Release(); send("keyup", e); return nil })
		window.Call("setTimeout", up, 100)
	}
	late := js.FuncOf(func(js.Value, []js.Value) any { release(); return nil })
	window.Call("addEventListener", "keydown", js.FuncOf(func(_ js.Value, args []js.Value) any {
		e := args[0]
		if !e.Get("isTrusted").Bool() || e.Get("code").String() != "KeyV" || !(e.Get("ctrlKey").Bool() || e.Get("metaKey").Bool()) {
			return nil
		}
		e.Call("stopImmediatePropagation") // the application's handler would keep the browser from pasting
		held = e
		window.Call("setTimeout", late, 50) // a browser that does not paste here
		return nil
	}), true)
	window.Call("addEventListener", "paste", js.FuncOf(func(_ js.Value, args []js.Value) any {
		data := args[0].Get("clipboardData")
		args[0].Call("preventDefault")
		c.text, c.html, c.image = data.Call("getData", "text/plain").String(), data.Call("getData", "text/html").String(), nil
		file := png(data)
		if c.text != "" || !file.Truthy() { // a word processor adds a picture of the text
			release()
			return nil
		}
		e := held
		held = js.Undefined() // reading may outlast the wait above
		var read js.Func
		read = js.FuncOf(func(_ js.Value, got []js.Value) any {
			read.Release()
			bytes := js.Global().Get("Uint8Array").New(got[0])
			c.image = make([]byte, bytes.Length())
			js.CopyBytesToGo(c.image, bytes)
			held = e
			release()
			return nil
		})
		file.Call("arrayBuffer").Call("then", read, ignore)
		return nil
	}))
}

// png is the PNG picture among what was pasted. Browsers offer screenshots and
// copied pictures as one.
func png(data js.Value) js.Value {
	files := data.Get("files")
	for i := range files.Length() {
		if f := files.Index(i); f.Get("type").String() == "image/png" {
			return f
		}
	}
	return js.Undefined()
}

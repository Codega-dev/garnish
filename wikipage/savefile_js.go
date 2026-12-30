//go:build js

package wikipage

import (
	"cmp"
	"mime"
	"path"
	"syscall/js"
)

// saveFile has the browser download a file.
func (p *Page) saveFile(name string, data []byte, done func(error)) {
	bytes := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(bytes, data)
	blob := js.Global().Get("Blob").New([]any{bytes}, map[string]any{"type": cmp.Or(mime.TypeByExtension(path.Ext(name)), "application/octet-stream")})
	urls := js.Global().Get("URL")
	url := urls.Call("createObjectURL", blob)
	doc := js.Global().Get("document")
	a := doc.Call("createElement", "a")
	a.Set("href", url)
	a.Set("download", name)
	doc.Get("body").Call("appendChild", a)
	a.Call("click")
	a.Call("remove")
	// The download has its own hold on the data by the next task.
	var revoke js.Func
	revoke = js.FuncOf(func(js.Value, []js.Value) any {
		urls.Call("revokeObjectURL", url)
		revoke.Release()
		return nil
	})
	js.Global().Call("setTimeout", revoke, 10_000)
	done(nil)
}

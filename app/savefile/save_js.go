//go:build js

package savefile

import (
	"syscall/js"

	"github.com/ricochet2200/glimmer/core"
)

// Save has the browser download data as the file name (see Name). done has that name, at once:
// where the file goes, and what it is called where there is one of that name, is the browser's.
func Save(_ core.Widget, name string, data []byte, done func(as string, err error)) {
	name = Name(name)
	bytes := js.Global().Get("Uint8Array").New(len(data))
	js.CopyBytesToJS(bytes, data)
	// Never the type of its ending: a browser that showed it in place of saving it would run a
	// page in it as one of the application's.
	blob := js.Global().Get("Blob").New([]any{bytes}, map[string]any{"type": "application/octet-stream"})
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
	done(name, nil)
}

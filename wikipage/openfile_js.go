//go:build js

package wikipage

import (
	"errors"
	"strings"
	"syscall/js"
)

// openFile asks for a file that ends in one of exts and reads it. Nothing is reported when the
// person chooses none.
func (p *Page) openFile(exts []string, done func(name string, data []byte, err error)) {
	in := js.Global().Get("document").Call("createElement", "input")
	in.Set("type", "file")
	in.Set("accept", strings.Join(exts, ","))
	var picked, read, failed js.Func
	name := ""
	read = js.FuncOf(func(_ js.Value, args []js.Value) any {
		bytes := js.Global().Get("Uint8Array").New(args[0])
		data := make([]byte, bytes.Length())
		js.CopyBytesToGo(data, bytes)
		p.post(func() { done(name, data, nil) })
		read.Release()
		failed.Release()
		return nil
	})
	failed = js.FuncOf(func(js.Value, []js.Value) any {
		p.post(func() { done(name, nil, errors.New("the browser could not read the file")) })
		read.Release()
		failed.Release()
		return nil
	})
	picked = js.FuncOf(func(js.Value, []js.Value) any {
		if f := in.Get("files").Index(0); f.Truthy() {
			name = f.Get("name").String()
			f.Call("arrayBuffer").Call("then", read, failed)
		}
		picked.Release()
		return nil
	})
	in.Call("addEventListener", "change", picked)
	in.Call("click")
}

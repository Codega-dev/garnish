//go:build js

package wikipage

import "syscall/js"

// openFile asks for a file that ends in ext and reads it. Nothing is reported when the
// person chooses none.
func (p *Page) openFile(ext string, done func(name string, data []byte, err error)) {
	in := js.Global().Get("document").Call("createElement", "input")
	in.Set("type", "file")
	in.Set("accept", ext)
	var picked, read js.Func
	name := ""
	read = js.FuncOf(func(_ js.Value, args []js.Value) any {
		bytes := js.Global().Get("Uint8Array").New(args[0])
		data := make([]byte, bytes.Length())
		js.CopyBytesToGo(data, bytes)
		p.post(func() { done(name, data, nil) })
		read.Release()
		return nil
	})
	picked = js.FuncOf(func(js.Value, []js.Value) any {
		if f := in.Get("files").Index(0); f.Truthy() {
			name = f.Get("name").String()
			f.Call("arrayBuffer").Call("then", read)
		}
		picked.Release()
		return nil
	})
	in.Call("addEventListener", "change", picked)
	in.Call("click")
}

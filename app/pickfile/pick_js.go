//go:build js

package pickfile

import (
	"errors"
	"strings"
	"syscall/js"

	"github.com/ricochet2200/glimmer/core"
)

func pick(_ core.Widget, a Ask, done func(chosen, error)) {
	in := js.Global().Get("document").Call("createElement", "input")
	in.Set("type", "file")
	in.Set("accept", strings.Join(a.Endings, ","))
	var changed, gone js.Func
	release := func() { changed.Release(); gone.Release() }
	changed = js.FuncOf(func(js.Value, []js.Value) any {
		if f := in.Get("files").Index(0); f.Truthy() {
			done(chosen{f.Get("name").String(), int64(f.Get("size").Float()), func() ([]byte, error) { return bytesOf(f) }}, nil)
		}
		release()
		return nil
	})
	gone = js.FuncOf(func(js.Value, []js.Value) any { release(); return nil })
	in.Call("addEventListener", "change", changed)
	in.Call("addEventListener", "cancel", gone)
	in.Call("click")
}

// bytesOf reads a file of the browser's. It waits, so it must not run in a js.Func.
func bytesOf(file js.Value) ([]byte, error) {
	type answer struct {
		data []byte
		err  error
	}
	got := make(chan answer, 1)
	read := js.FuncOf(func(_ js.Value, args []js.Value) any {
		bytes := js.Global().Get("Uint8Array").New(args[0])
		data := make([]byte, bytes.Length())
		js.CopyBytesToGo(data, bytes)
		got <- answer{data: data}
		return nil
	})
	defer read.Release()
	failed := js.FuncOf(func(js.Value, []js.Value) any {
		got <- answer{err: errors.New("the browser could not read it")}
		return nil
	})
	defer failed.Release()
	file.Call("arrayBuffer").Call("then", read, failed)
	a := <-got
	return a.data, a.err
}

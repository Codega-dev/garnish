//go:build js

package localfonts

import (
	"context"
	"errors"
	"sync"
	"syscall/js"
)

type jsBackend struct {
	mu sync.Mutex
}

func newBackend() Backend { return &jsBackend{} }

func newDefaultClient() *Client { return NewClient(newBackend()) }

func (b *jsBackend) Supported() bool {
	return !js.Global().Get("queryLocalFonts").IsUndefined()
}

func (b *jsBackend) Permission(ctx context.Context) (Permission, error) {
	if !b.Supported() {
		return PermissionDenied, ErrUnavailable
	}
	nav := js.Global().Get("navigator")
	perm := nav.Get("permissions")
	if perm.IsUndefined() || perm.IsNull() {
		return PermissionPrompt, nil
	}
	obj := js.Global().Get("Object").New()
	obj.Set("name", "local-fonts")
	p := perm.Call("query", obj)
	v, err := awaitPromise(p)
	if err != nil {
		return PermissionPrompt, nil
	}
	switch v.Get("state").String() {
	case "granted":
		return PermissionGranted, nil
	case "denied":
		return PermissionDenied, nil
	default:
		return PermissionPrompt, nil
	}
}

func (b *jsBackend) Request(ctx context.Context) (Permission, error) {
	if !b.Supported() {
		return PermissionDenied, ErrUnavailable
	}
	_, err := b.Fonts(ctx)
	if err != nil {
		return PermissionDenied, err
	}
	return b.Permission(ctx)
}

func (b *jsBackend) Fonts(ctx context.Context) ([]Font, error) {
	if !b.Supported() {
		return nil, ErrUnavailable
	}
	v, err := awaitPromise(js.Global().Call("queryLocalFonts"))
	if err != nil {
		return nil, err
	}
	n := v.Length()
	out := make([]Font, 0, n)
	for i := 0; i < n; i++ {
		e := v.Index(i)
		out = append(out, Font{
			Family:         jsStr(e, "family"),
			FullName:       jsStr(e, "fullName"),
			PostscriptName: jsStr(e, "postscriptName"),
			Style:          jsStr(e, "style"),
		})
	}
	return out, nil
}

func (b *jsBackend) File(ctx context.Context, f Font) ([]byte, error) {
	if !b.Supported() {
		return nil, ErrUnavailable
	}
	// queryLocalFonts returns FontData entries whose blob() carries the
	// file; match the face in one query.
	v, err := awaitPromise(js.Global().Call("queryLocalFonts"))
	if err != nil {
		return nil, err
	}
	for i := 0; i < v.Length(); i++ {
		e := v.Index(i)
		if jsStr(e, "family") == f.Family && jsStr(e, "fullName") == f.FullName {
			blob, err := awaitPromise(e.Call("blob"))
			if err != nil {
				return nil, err
			}
			return blobBytes(blob)
		}
	}
	return nil, errors.New("localfonts: face not found")
}

func blobBytes(blob js.Value) ([]byte, error) {
	// Use FileReader to read the blob as an ArrayBuffer.
	fr := js.Global().Get("FileReader").New()
	done := make(chan js.Value, 1)
	finish := func(v js.Value) {
		select {
		case done <- v:
		default:
		}
	}
	onLoad := js.FuncOf(func(_ js.Value, args []js.Value) any {
		finish(fr.Get("result"))
		return nil
	})
	onFail := js.FuncOf(func(_ js.Value, args []js.Value) any {
		finish(js.Null())
		return nil
	})
	fr.Set("onload", onLoad)
	fr.Set("onerror", onFail)
	fr.Set("onabort", onFail)
	defer onLoad.Release()
	defer onFail.Release()
	fr.Call("readAsArrayBuffer", blob)
	buf := <-done
	if buf.Type() != js.TypeObject {
		return nil, errors.New("localfonts: blob read failed")
	}
	n := buf.Get("byteLength").Int()
	arr := js.Global().Get("Uint8Array").New(buf)
	out := make([]byte, n)
	js.CopyBytesToGo(out, arr)
	return out, nil
}

func awaitPromise(p js.Value) (js.Value, error) {
	type outcome struct {
		val js.Value
		err error
	}
	ch := make(chan outcome, 1)
	onOK := js.FuncOf(func(_ js.Value, args []js.Value) any {
		var v js.Value
		if len(args) > 0 {
			v = args[0]
		}
		ch <- outcome{val: v}
		return nil
	})
	onErr := js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) > 0 && !args[0].IsUndefined() && !args[0].IsNull() {
			ch <- outcome{err: errors.New(args[0].Get("name").String() + ": " + args[0].Get("message").String())}
			return nil
		}
		ch <- outcome{err: errors.New("localfonts: promise rejected")}
		return nil
	})
	p.Call("then", onOK)
	p.Call("catch", onErr)
	out := <-ch
	onOK.Release()
	onErr.Release()
	return out.val, out.err
}

func jsStr(v js.Value, prop string) string {
	p := v.Get(prop)
	if p.Type() == js.TypeString {
		return p.String()
	}
	return ""
}

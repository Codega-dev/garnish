//go:build js

package userstore

import (
	"fmt"
	"syscall/js"
)

// Get is the value under key, "" when there is none.
func (s Store) Get(key string) (v string) {
	defer func() { _ = recover() }() // the browser may forbid storage
	if got := js.Global().Get("localStorage").Call("getItem", s.name(key)); got.Type() == js.TypeString {
		v = got.String()
	}
	return v
}

// Set keeps value under key; "" removes it.
//
// **On error:** the browser stored nothing, because the storage is full or not
// allowed.
func (s Store) Set(key, value string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("the browser stored nothing: %v", r)
		}
	}()
	ls := js.Global().Get("localStorage")
	if value == "" {
		ls.Call("removeItem", s.name(key))
	} else {
		ls.Call("setItem", s.name(key), value)
	}
	return nil
}

// Watch calls fn when another window or tab changed the value under key. fn runs
// outside the UI goroutine; it reads the value with Get there. stop ends it.
func (s Store) Watch(key string, fn func()) (stop func()) {
	heard := js.FuncOf(func(_ js.Value, args []js.Value) any {
		// A null key means that everything was cleared.
		if k := args[0].Get("key"); k.IsNull() || k.String() == s.name(key) {
			fn()
		}
		return nil
	})
	js.Global().Call("addEventListener", "storage", heard)
	return func() {
		js.Global().Call("removeEventListener", "storage", heard)
		heard.Release()
	}
}

//go:build js

package heldedits

import (
	"fmt"
	"syscall/js"
)

type browser struct{}

// Browser is the storage of the browser that the page is in.
func Browser() Storage { return browser{} }

// call calls a method of localStorage, which throws when the browser refuses.
func call(method string, args ...any) (v js.Value, err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("heldedits: %s: %v", method, r)
		}
	}()
	return js.Global().Get("localStorage").Call(method, args...), nil
}

func (browser) Names() []string {
	var out []string
	for i := 0; ; i++ {
		name, err := call("key", i)
		if err != nil || name.Type() != js.TypeString {
			return out
		}
		out = append(out, name.String())
	}
}

func (browser) Get(name string) string {
	v, err := call("getItem", name)
	if err != nil || v.Type() != js.TypeString {
		return ""
	}
	return v.String()
}

func (browser) Set(name, value string) error {
	_, err := call("setItem", name, value)
	return err
}

func (browser) Remove(name string) { _, _ = call("removeItem", name) }

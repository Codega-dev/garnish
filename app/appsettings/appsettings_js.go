//go:build js

package appsettings

import "syscall/js"

const inBrowser = true

// localStorage is the browser's localStorage wrapped as a kvStore so the
// build-neutral loadFrom/saveTo can persist without touching syscall/js.
type localStorage struct {
	ls js.Value
}

func (l localStorage) Get(key string) string { return lsGet(l.ls, key) }

func (l localStorage) Set(key, value string) { lsSet(l.ls, key, value) }

func browserStore() kvStore { return localStorage{js.Global().Get("localStorage")} }

func pageOrigin() string { return js.Global().Get("location").Get("origin").String() }

func lsGet(ls js.Value, key string) string {
	v := ls.Call("getItem", key)
	if v.IsNull() || v.IsUndefined() {
		return ""
	}
	return v.String()
}

func lsSet(ls js.Value, key, value string) {
	if value == "" {
		ls.Call("removeItem", key)
	} else {
		ls.Call("setItem", key, value)
	}
}

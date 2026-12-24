//go:build js

package appsettings

import "syscall/js"

const inBrowser = true

// localStorage is the browser's localStorage wrapped as a KVStore so the
// build-neutral loadFrom/saveTo can persist without touching syscall/js.
type localStorage struct {
	ls js.Value
}

func (l localStorage) Get(key string) string { return lsGet(l.ls, key) }

func (l localStorage) Set(key, value string) error { return lsSet(l.ls, key, value) }

func browserStore() KVStore { return localStorage{js.Global().Get("localStorage")} }

func pageOrigin() string { return js.Global().Get("location").Get("origin").String() }

func lsGet(ls js.Value, key string) string {
	v := ls.Call("getItem", key)
	if v.IsNull() || v.IsUndefined() {
		return ""
	}
	return v.String()
}

// lsSet stores value under key, or removes the key for "". setItem throws
// when the storage is full; that arrives as a js.Error panic and is returned
// as the error, so a refused save is reported instead of ending the app.
func lsSet(ls js.Value, key, value string) (err error) {
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(js.Error)
			if !ok {
				panic(r)
			}
			err = e
		}
	}()
	if value == "" {
		ls.Call("removeItem", key)
	} else {
		ls.Call("setItem", key, value)
	}
	return nil
}

//go:build js

package appsettings

import (
	"strings"
	"syscall/js"
)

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

// goodbyeKey is where ReloadPage leaves its words, in the storage of the tab. web/index.html
// reads it too: with it, the app starts without a sign-in, instead of sending the person
// to sign in at once.
const goodbyeKey = "garnish_signed_out"

// ReloadPage loads the web page anew, which ends everything that runs in it. When nobody is
// signed in any more, the next one shows the page to sign in with the words goodbye, "" for
// none. It returns before the page has gone, and the browser may have asked the person to
// stay.
func ReloadPage(goodbye string) {
	if stored().APIKey == "" {
		_ = lsSet(js.Global().Get("sessionStorage"), goodbyeKey, goodbye+" ")
	}
	js.Global().Get("location").Call("reload")
}

// Goodbye are the words that the page before left for this one, "" for none.
func Goodbye() string {
	return strings.TrimSpace(lsGet(js.Global().Get("sessionStorage"), goodbyeKey))
}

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

//go:build js

package signin

import (
	"fmt"
	"net/url"
	"syscall/js"
)

// Start sends this tab, or with KeepPage a window of its own, to the server, which
// comes back to the address of this page with the key in its fragment.
//
// done is called only on a failure. A sign-in that succeeds arrives as a new page,
// or from the window as a change of what the page's script stores.
func Start(r Request, done func(key string, err error)) {
	if err := start(r); err != nil {
		done("", err)
	}
}

func start(r Request) (err error) {
	defer func() {
		if e := recover(); e != nil {
			err = fmt.Errorf("the browser did not start the sign-in: %v", e)
		}
	}()
	loc := js.Global().Get("location")
	back, err := url.Parse(loc.Get("href").String())
	if err != nil {
		return err
	}
	fragment := loc.Get("hash").String()
	back.RawQuery, back.Fragment, back.RawFragment = "", "", ""
	session := js.Global().Get("sessionStorage")
	if r.KeepPage {
		// The window starts with a copy of this tab's sessionStorage.
		session.Call("setItem", AttemptKey(r.App), AttemptWindow)
		defer session.Call("removeItem", AttemptKey(r.App))
		win := js.Global().Call("open", r.loginURL(back.String()), "_blank", "popup,width=520,height=720")
		if win.IsNull() || win.IsUndefined() {
			return ErrBlocked
		}
		return nil
	}
	session.Call("setItem", AttemptKey(r.App), AttemptPage)
	session.Call("setItem", ReturnKey(r.App), fragment)
	loc.Set("href", r.loginURL(back.String()))
	return nil
}

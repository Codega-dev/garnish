//go:build js

package signin

import (
	"crypto/rand"
	"errors"
	"net/url"
	"sync"
	"syscall/js"
)

// Prove has the person sign in again in a window of its own and calls done with the
// proof, or with why there is none, from another goroutine. This page stays as it is.
// Call it in answer to a click, or the browser blocks the window. cancel gives up, and
// done is not called then.
//
// Nothing tells when the person closes the window: to this page a window at some
// providers looks closed while it is open. So the application offers a way to stop
// waiting.
func Prove(r ProofRequest, done func(proof string, err error)) (cancel func()) {
	a := newAttempt(done)
	if err := a.open(r); err != nil {
		go a.finish("", err)
	}
	return a.cancel
}

// open opens the window at once, while the click still counts, and sends it on its way
// when the server has said where.
func (a *attempt) open(r ProofRequest) (err error) {
	defer func() {
		if recover() != nil {
			err = errors.New("the browser did not start the sign-in")
		}
	}()
	global := js.Global()
	loc := global.Get("location")
	back, err := url.Parse(loc.Get("href").String())
	if err != nil {
		return err
	}
	back.RawQuery, back.Fragment, back.RawFragment = "", "", ""

	name := ProofAttemptKey(r.App) + " " + rand.Text()
	channel := global.Get("BroadcastChannel").New(name)
	take := js.FuncOf(func(_ js.Value, args []js.Value) any {
		m := args[0].Get("data")
		if a.ctx.Err() != nil || m.Type() != js.TypeObject {
			return nil
		}
		text := func(key string) string {
			if v := m.Get(key); v.Type() == js.TypeString {
				return v.String()
			}
			return ""
		}
		channel.Call("postMessage", "taken")
		go a.answered(text("proof"), text("error"))
		return nil
	})
	channel.Set("onmessage", take)
	var closing sync.Once
	hangUp := func() {
		closing.Do(func() {
			channel.Set("onmessage", js.Null())
			channel.Call("close")
			take.Release()
		})
	}

	// The window starts with a copy of this tab's sessionStorage.
	session := global.Get("sessionStorage")
	session.Call("setItem", ProofAttemptKey(r.App), name)
	win := global.Call("open", "", "_blank", "popup,width=520,height=720")
	session.Call("removeItem", ProofAttemptKey(r.App))
	if win.IsNull() || win.IsUndefined() {
		hangUp()
		return ErrBlocked
	}
	win.Set("opener", js.Null()) // the provider has no business with this page
	page := win.Get("document")
	page.Get("documentElement").Get("style").Set("colorScheme", "light dark")
	page.Set("title", "Sign in again")
	page.Get("body").Set("textContent", "One moment…")

	go func() {
		<-a.ctx.Done()
		a.finish("", errSlow)
		hangUp()
		win.Call("close")
	}()
	go func() {
		to, err := r.begin(a.ctx, back.String())
		if err == nil {
			err = keepsFragment(back, to)
		}
		if err != nil {
			a.finish("", err)
			return
		}
		if a.ctx.Err() == nil {
			win.Get("location").Call("replace", to)
		}
	}()
	return nil
}

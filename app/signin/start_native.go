//go:build !js

package signin

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"html"
	"net"
	"net/http"
	"net/url"
	"sync"
	"sync/atomic"
	"time"

	"example.com/garnish/app/openurl"
)

// loginTimeout bounds how long the loopback listener waits for the browser flow
// to come back before giving up and freeing the port.
const loginTimeout = 5 * time.Minute

// lastPageWithin is how long the listener stays for the page that says it is over.
const lastPageWithin = 10 * time.Second

// openBrowser launches the system browser; tests replace it to stub the launch.
var openBrowser = openurl.Open

// Start runs the omni SSO loopback flow (RFC 8252 native-app pattern): it opens the
// system browser at omni's /auth/<connection>/login with a listener on 127.0.0.1 as
// the redirect and token_type=apikey, and reports the per-user API key the callback
// hands back. done is invoked from a background goroutine exactly once; the caller
// marshals it to the UI.
func Start(r Request, done func(key string, err error)) {
	var once sync.Once
	finish := func(key string, err error) { once.Do(func() { done(key, err) }) }
	ctx, stop := context.WithTimeout(context.Background(), loginTimeout)
	redirect, err := listen(ctx, r.App, "You're signed in.", func(q url.Values) error {
		token := q.Get("token")
		if token == "" {
			err := errors.New("callback carried no token")
			finish("", err)
			return err
		}
		finish(token, nil)
		return nil
	}, func(err error) {
		if err == nil {
			err = errors.New("sign-in timed out — please try again")
		}
		finish("", err)
		stop()
	})
	if err != nil {
		stop()
		finish("", err)
		return
	}
	if err := openBrowser(r.loginURL(redirect)); err != nil {
		finish("", fmt.Errorf("open browser: %w", err))
		stop()
	}
}

// Prove has the person sign in again in the system's browser and calls done with the
// proof, or with why there is none, from another goroutine. cancel gives up, and done
// is not called then. Nothing tells when the person closes the browser's tab, so the
// application offers a way to stop waiting.
func Prove(r ProofRequest, done func(proof string, err error)) (cancel func()) {
	a := newAttempt(done)
	go func() {
		// The listener outlives an attempt that was answered, for its last page.
		var answered atomic.Bool
		ctx, stop := context.WithCancel(context.Background())
		context.AfterFunc(a.ctx, func() {
			if !answered.Load() {
				stop()
			}
		})
		redirect, err := listen(ctx, r.App, "Thank you, that was you.", func(q url.Values) error {
			answered.Store(true)
			proof, code := q.Get("signing_proof"), q.Get("signing_error")
			a.answered(proof, code)
			if proof == "" || code != "" {
				return errors.New("no proof")
			}
			return nil
		}, func(err error) {
			if err == nil {
				err = errSlow
			}
			a.finish("", err)
			stop()
		})
		if err != nil {
			a.finish("", err)
			stop()
			return
		}
		to, err := r.begin(a.ctx, redirect)
		if err == nil && a.ctx.Err() == nil && openBrowser(to) != nil {
			err = errors.New("the browser could not be opened")
		}
		if err != nil {
			a.finish("", err)
		}
	}()
	return a.cancel
}

// listen waits on 127.0.0.1 for the browser to come back from the server, once, and
// answers the address it is to come back to. That holds a number made for this one
// sign-in, so nothing that did not begin here is taken. take gets the answer, whose
// error has the browser say that it failed. The listener ends after the last page, or
// with ctx; ended is told then, with what broke it if anything did.
func listen(ctx context.Context, app, thanks string, take func(url.Values) error, ended func(error)) (redirect string, err error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", fmt.Errorf("start local listener: %w", err)
	}
	ctx, stop := context.WithCancel(ctx)
	addr, nonce := ln.Addr().String(), rand.Text()
	cbPath, donePath := "/cb/"+nonce, "/done/"+nonce
	var taken atomic.Bool

	page := func(answer func(http.ResponseWriter, *http.Request)) http.HandlerFunc {
		return func(w http.ResponseWriter, req *http.Request) {
			if req.Method != http.MethodGet {
				w.WriteHeader(http.StatusMethodNotAllowed)
				return
			}
			if req.Host != addr {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Referrer-Policy", "no-referrer")
			answer(w, req)
		}
	}
	mux := http.NewServeMux()
	mux.HandleFunc(cbPath, page(func(w http.ResponseWriter, req *http.Request) {
		time.AfterFunc(lastPageWithin, stop)
		if !taken.Swap(true) && take(req.URL.Query()) != nil {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(closeTabHTML(app, "Sign-in failed. Close this tab and try again in "+app+".")))
			stop()
			return
		}
		w.Header().Set("Location", fmt.Sprintf("http://%s%s", addr, donePath))
		w.WriteHeader(http.StatusSeeOther)
	}))
	mux.HandleFunc(donePath, page(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(closeTabHTML(app, thanks+" Close this tab and return to "+app+".")))
		stop()
	}))
	srv := &http.Server{Handler: mux}
	served := make(chan error, 1)
	go func() { served <- srv.Serve(ln) }()
	go func() {
		var broke error
		select {
		case err := <-served:
			broke = fmt.Errorf("local callback server: %w", err)
		case <-ctx.Done():
			last, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			defer cancel()
			_ = srv.Shutdown(last) // it lets the last page out
		}
		stop()
		ended(broke)
	}()
	return "http://" + addr + cbPath, nil
}

func closeTabHTML(app, msg string) string {
	return `<!doctype html><html><head><meta charset="utf-8"><title>` + html.EscapeString(app) + `</title></head>` +
		`<body style="font-family:system-ui;max-width:32rem;margin:4rem auto;text-align:center">` +
		`<h2>` + html.EscapeString(msg) + `</h2></body></html>`
}

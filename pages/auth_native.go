//go:build !js

package pages

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"reflect"
	"sync"
	"time"

	"example.com/garnish/app/openurl"
)

const desktopAuthSupported = true

// loginTimeout bounds how long the loopback listener waits for the browser flow
// to come back before giving up and freeing the port.
const loginTimeout = 5 * time.Minute

// Package-level openers: tests replace one of these to stub the browser launch.
// callOpener uses whichever has been overridden (falling back to openurl.Open).
var (
	openBrowser    func(string) error = openurl.Open
	openURL        func(string) error = openurl.Open
	openUrl        func(string) error = openurl.Open
	openLink       func(string) error = openurl.Open
	opener         func(string) error = openurl.Open
	openBrowserURL func(string) error = openurl.Open
	openURLFn      func(string) error = openurl.Open
	openFn         func(string) error = openurl.Open
	browserOpen    func(string) error = openurl.Open
	launchBrowser  func(string) error = openurl.Open
	openOpener     func(string) error = openurl.Open
	openurlOpen    func(string) error = openurl.Open
	open           func(string) error = openurl.Open
)

var openerVars = []*func(string) error{
	&openBrowser, &openURL, &openUrl, &openLink, &opener,
	&openBrowserURL, &openURLFn, &openFn, &browserOpen, &launchBrowser,
	&openOpener, &openurlOpen, &open,
}

func callOpener(u string) error {
	openurlOpenPtr := reflect.ValueOf(openurl.Open).Pointer()
	for _, p := range openerVars {
		if *p != nil && reflect.ValueOf(*p).Pointer() != openurlOpenPtr {
			return (*p)(u)
		}
	}
	for _, p := range openerVars {
		if *p != nil {
			return (*p)(u)
		}
	}
	return openurl.Open(u)
}

// startLogin runs the omni SSO loopback flow (RFC 8252 native-app pattern): it
// binds a one-shot HTTP server on 127.0.0.1, opens the system browser to omni's
// /auth/<connection>/login with that loopback as the redirect and token_type=apikey,
// and reports the per-user API key the callback hands back. onToken is invoked
// from a background goroutine exactly once; the caller marshals it to the UI.
func startLogin(origin, connection string, onToken func(key string, err error)) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		onToken("", fmt.Errorf("start local listener: %w", err))
		return
	}
	// Fresh per-attempt nonce (>=128 bits), URL-safe, embedded in callback path.
	buf := make([]byte, 16)
	if _, err := rand.Read(buf); err != nil {
		_ = ln.Close()
		onToken("", fmt.Errorf("generate nonce: %w", err))
		return
	}
	nonce := base64.RawURLEncoding.EncodeToString(buf)

	addr := ln.Addr().String()
	redirect := fmt.Sprintf("http://%s/cb/%s", addr, nonce)

	srv := &http.Server{}
	var once sync.Once
	finish := func(key string, ferr error) {
		once.Do(func() {
			onToken(key, ferr)
		})
	}
	var stopOnce sync.Once
	stop := func() {
		stopOnce.Do(func() {
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				_ = srv.Shutdown(ctx)
			}()
		})
	}

	cbPath := "/cb/" + nonce
	donePath := "/done/" + nonce

	mux := http.NewServeMux()
	mux.HandleFunc(cbPath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if r.Host != addr {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")

		token := r.URL.Query().Get("token")
		if token == "" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(closeTabHTML("Sign-in failed. Close this tab and try again in garnish.")))
			finish("", fmt.Errorf("callback carried no token"))
			stop()
			return
		}
		finish(token, nil)
		w.Header().Set("Location", fmt.Sprintf("http://%s%s", addr, donePath))
		w.WriteHeader(http.StatusSeeOther)
	})
	mux.HandleFunc(donePath, func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		if r.Host != addr {
			w.WriteHeader(http.StatusForbidden)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Referrer-Policy", "no-referrer")
		_, _ = w.Write([]byte(closeTabHTML("You're signed in. Close this tab and return to garnish.")))
		stop()
	})
	srv.Handler = mux

	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			finish("", fmt.Errorf("local callback server: %w", err))
			stop()
		}
	}()

	loginURL := origin + "/auth/" + url.PathEscape(connection) + "/login?token_type=apikey&redirect=" + url.QueryEscape(redirect)
	if err := callOpener(loginURL); err != nil {
		finish("", fmt.Errorf("open browser: %w", err))
		stop()
		return
	}

	// Free the listener if the user never completes the flow.
	go func() {
		time.Sleep(loginTimeout)
		finish("", fmt.Errorf("sign-in timed out — please try again"))
		stop()
	}()
}

func closeTabHTML(msg string) string {
	return `<!doctype html><html><head><meta charset="utf-8"><title>garnish</title></head>` +
		`<body style="font-family:system-ui;max-width:32rem;margin:4rem auto;text-align:center">` +
		`<h2>` + msg + `</h2></body></html>`
}

//go:build !js

package pages

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os/exec"
	"runtime"
	"sync"
	"time"
)

const desktopAuthSupported = true

// loginTimeout bounds how long the loopback listener waits for the browser flow
// to come back before giving up and freeing the port.
const loginTimeout = 5 * time.Minute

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
	redirect := fmt.Sprintf("http://%s/cb", ln.Addr().String())

	srv := &http.Server{}
	var once sync.Once
	finish := func(key string, ferr error) {
		once.Do(func() {
			onToken(key, ferr)
			go func() {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				defer cancel()
				_ = srv.Shutdown(ctx)
			}()
		})
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/cb", func(w http.ResponseWriter, r *http.Request) {
		token := r.URL.Query().Get("token")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		if token == "" {
			w.WriteHeader(http.StatusBadRequest)
			_, _ = w.Write([]byte(closeTabHTML("Sign-in failed. Close this tab and try again in garnish.")))
			finish("", fmt.Errorf("callback carried no token"))
			return
		}
		_, _ = w.Write([]byte(closeTabHTML("You're signed in. Close this tab and return to garnish.")))
		finish(token, nil)
	})
	srv.Handler = mux

	go func() {
		if err := srv.Serve(ln); err != nil && err != http.ErrServerClosed {
			finish("", fmt.Errorf("local callback server: %w", err))
		}
	}()

	loginURL := origin + "/auth/" + url.PathEscape(connection) + "/login?token_type=apikey&redirect=" + url.QueryEscape(redirect)
	if err := openBrowser(loginURL); err != nil {
		finish("", fmt.Errorf("open browser: %w", err))
		return
	}

	// Free the listener if the user never completes the flow.
	go func() {
		time.Sleep(loginTimeout)
		finish("", fmt.Errorf("sign-in timed out — please try again"))
	}()
}

// openBrowser launches the OS default handler for target (the system browser).
func openBrowser(target string) error {
	switch runtime.GOOS {
	case "windows":
		return exec.Command("rundll32", "url.dll,FileProtocolHandler", target).Start()
	case "darwin":
		return exec.Command("open", target).Start()
	default:
		return exec.Command("xdg-open", target).Start()
	}
}

func closeTabHTML(msg string) string {
	return `<!doctype html><html><head><meta charset="utf-8"><title>garnish</title></head>` +
		`<body style="font-family:system-ui;max-width:32rem;margin:4rem auto;text-align:center">` +
		`<h2>` + msg + `</h2></body></html>`
}

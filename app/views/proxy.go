package views

import (
	"context"
	"strings"

	"github.com/ricochet2200/glimmer/action"
)

// Proxy builds the scope fallback that forwards plugin-prefixed commands
// to their reverse-RPC handlers: a wire naming "mci.decide" calls handler
// "mci.decide" with the wire args in order. match decides which ids proxy
// (host commands stay local); call performs the transport; onResult
// reports one human line per call. The transport runs off-goroutine —
// onResult fires wherever call returns, so hosts hop it onto the UI loop
// (enqueue). The immediate result is empty; the reply's message arrives
// later through onResult, which hosts show as the view's result line.
//
// The fallback answers only matched ids and declines the rest
// (handled=false), so resolution keeps walking — inside a sealed scope
// that walk stops at the seal instead of reaching the application.
//
// DottedIDs matches any id containing a dot — the plugin-prefix
// convention — leaving bare host ids ("selectTicket", "refresh") local.
func Proxy(match func(id string) bool, call func(handler string, args []any) (string, error), onResult func(string)) action.FallbackFunc {
	return func(_ context.Context, id string, args action.Args) (action.Result, bool, error) {
		if match == nil || call == nil || !match(id) {
			return action.Result{}, false, nil
		}
		vals := positionalValues(args)
		go func() {
			line, err := call(id, vals)
			if err != nil {
				line = "failed: " + err.Error()
			}
			if onResult != nil {
				onResult(line)
			}
		}()
		return action.Result{}, true, nil
	}
}

func DottedIDs(id string) bool { return strings.Contains(id, ".") }

package pages

import (
	"sync"
	"testing"
)

// loginCall is one sign-in flow a test saw start.
type loginCall struct{ origin, connection string }

// recordLogins replaces beginLogin for one test with a recorder and returns
// the calls it sees. It never opens a browser and never completes the flow.
func recordLogins(t *testing.T) func() []loginCall {
	t.Helper()
	var mu sync.Mutex
	var calls []loginCall
	prev := beginLogin
	beginLogin = func(origin, connection string, _ func(string, error)) {
		mu.Lock()
		defer mu.Unlock()
		calls = append(calls, loginCall{origin, connection})
	}
	t.Cleanup(func() { beginLogin = prev })
	return func() []loginCall {
		mu.Lock()
		defer mu.Unlock()
		return append([]loginCall(nil), calls...)
	}
}

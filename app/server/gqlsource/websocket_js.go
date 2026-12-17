//go:build js

package gqlsource

import (
	"context"
	"fmt"
	"sync"
	"syscall/js"
	"time"
)

// jsConn is the browser transport behind wsTransport: the browser's
// WebSocket speaking graphql-transport-ws. It makes no protocol decisions:
// no JSON, no message types, no timers other than the dial's own wait —
// liveness lives in the build-neutral pumpConn.
//
// **invariant:** no callback blocks; a callback that waited on a channel
// would stop the browser's event loop and deadlock the page (chatloop's
// onNext issues an HTTP fetch on the pump goroutine, which needs the loop),
// so callbacks only append under a mutex and signal without blocking.
// **invariant:** every js.Func is released exactly once, after it is
// detached (set to null), so the browser can never call a released
// function.
// **invariant:** close releases every waiting goroutine: it closes done,
// which unblocks readMessage and the dial wait.
type jsConn struct {
	ws js.Value

	mu         sync.Mutex
	queue      [][]byte      // text messages in arrival order
	pendingErr error         // non-string frame recorded for the next read
	doneErr    error         // reason recorded by onclose/onerror
	signal     chan struct{} // capacity 1; notified when queue/pendingErr arrives
	done       chan struct{}

	doneOnce  sync.Once
	closeOnce sync.Once
	onOpen    js.Func
	onMsg     js.Func
	onErr     js.Func
	onCls     js.Func
}

// dialTransport opens the browser transport: a WebSocket to wsURL with the
// graphql-transport-ws subprotocol. The API key is not used here; the pump
// sends it in connection_init, and that is how this build authenticates.
func dialTransport(ctx context.Context, wsURL, apiKey string, handshake time.Duration) (wsTransport, error) {
	_ = apiKey // authenticated via connection_init, not the dial
	var ws js.Value
	var ctorErr error
	func() {
		defer func() {
			if r := recover(); r != nil {
				ctorErr = fmt.Errorf("gqlsource: dialing %s: %v", wsURL, r)
			}
		}()
		ws = js.Global().Get("WebSocket").New(wsURL, "graphql-transport-ws")
	}()
	if ctorErr != nil {
		return nil, ctorErr
	}
	c := &jsConn{
		ws:     ws,
		signal: make(chan struct{}, 1),
		done:   make(chan struct{}),
	}
	openCh := make(chan struct{}, 1)
	failCh := make(chan error, 2)

	c.onOpen = js.FuncOf(func(js.Value, []js.Value) any {
		select {
		case openCh <- struct{}{}:
		default:
		}
		return nil
	})
	c.onErr = js.FuncOf(func(this js.Value, args []js.Value) any {
		c.mu.Lock()
		if c.doneErr == nil {
			c.doneErr = fmt.Errorf("gqlsource: dialing %s: websocket error", wsURL)
		}
		c.mu.Unlock()
		select {
		case failCh <- fmt.Errorf("gqlsource: dialing %s: websocket error", wsURL):
		default:
		}
		c.finishClose()
		return nil
	})
	c.onCls = js.FuncOf(func(this js.Value, args []js.Value) any {
		code := 0
		if len(args) > 0 && !args[0].IsUndefined() {
			v := args[0].Get("code")
			if !v.IsUndefined() {
				code = v.Int()
			}
		}
		c.mu.Lock()
		if c.doneErr == nil {
			c.doneErr = fmt.Errorf("gqlsource: dialing %s: closed with code %d", wsURL, code)
		}
		c.mu.Unlock()
		select {
		case failCh <- fmt.Errorf("gqlsource: dialing %s: closed with code %d", wsURL, code):
		default:
		}
		c.finishClose()
		return nil
	})
	c.onMsg = js.FuncOf(func(this js.Value, args []js.Value) any {
		// Never block: append under the mutex, signal without blocking.
		if len(args) == 0 {
			return nil
		}
		data := args[0].Get("data")
		c.mu.Lock()
		if data.Type() == js.TypeString {
			c.queue = append(c.queue, []byte(data.String()))
		} else if c.pendingErr == nil {
			c.pendingErr = fmt.Errorf("gqlsource: websocket binary frame unsupported")
		}
		c.mu.Unlock()
		select {
		case c.signal <- struct{}{}:
		default:
		}
		return nil
	})

	ws.Set("onopen", c.onOpen)
	ws.Set("onmessage", c.onMsg)
	ws.Set("onerror", c.onErr)
	ws.Set("onclose", c.onCls)

	timer := time.NewTimer(handshake)
	defer timer.Stop()
	select {
	case <-openCh:
		return c, nil
	case err := <-failCh:
		c.close()
		return nil, err
	case <-ctx.Done():
		c.close()
		return nil, fmt.Errorf("gqlsource: dialing %s: %v", wsURL, ctx.Err())
	case <-timer.C:
		c.close()
		return nil, fmt.Errorf("gqlsource: dialing %s: no open within %s", wsURL, handshake)
	}
}

// finishClose closes done exactly once. Callbacks use it so a close/error
// event releases waiters without detaching handlers; close does the full
// detach plus release.
func (c *jsConn) finishClose() {
	c.doneOnce.Do(func() { close(c.done) })
}

// readMessage returns the oldest queued text message, or the recorded
// binary-frame error. It waits on the signal channel or done; once done is
// closed and the queue is empty, it returns an error.
func (c *jsConn) readMessage() ([]byte, error) {
	for {
		c.mu.Lock()
		if c.pendingErr != nil {
			err := c.pendingErr
			c.pendingErr = nil
			c.mu.Unlock()
			return nil, err
		}
		if len(c.queue) > 0 {
			m := c.queue[0]
			c.queue = c.queue[1:]
			c.mu.Unlock()
			return m, nil
		}
		select {
		case <-c.done:
			doneErr := c.doneErr
			c.mu.Unlock()
			if doneErr != nil {
				return nil, doneErr
			}
			return nil, fmt.Errorf("gqlsource: websocket closed")
		default:
		}
		c.mu.Unlock()
		select {
		case <-c.signal:
		case <-c.done:
		}
	}
}

// writeText sends text as one WebSocket message. It returns an error when
// done is closed or readyState is not OPEN. The browser buffers sends, so
// there is no write deadline; the pump's watchdog catches a dead link.
func (c *jsConn) writeText(data []byte) error {
	select {
	case <-c.done:
		return fmt.Errorf("gqlsource: websocket closed")
	default:
	}
	// WebSocket.OPEN is 1.
	if v := c.ws.Get("readyState"); !v.IsUndefined() && v.Int() != 1 {
		return fmt.Errorf("gqlsource: websocket not open")
	}
	var callErr error
	func() {
		defer func() {
			if r := recover(); r != nil {
				callErr = fmt.Errorf("gqlsource: websocket send: %v", r)
			}
		}()
		c.ws.Call("send", string(data))
	}()
	return callErr
}

// close is idempotent: it closes done (releasing blocked readers),
// detaches the handlers before releasing every js.Func, and closes the
// socket with code 1000.
func (c *jsConn) close() error {
	c.closeOnce.Do(func() {
		c.doneOnce.Do(func() { close(c.done) })
		c.ws.Set("onopen", js.Null())
		c.ws.Set("onmessage", js.Null())
		c.ws.Set("onerror", js.Null())
		c.ws.Set("onclose", js.Null())
		c.onOpen.Release()
		c.onMsg.Release()
		c.onErr.Release()
		c.onCls.Release()
		func() {
			defer func() { _ = recover() }()
			c.ws.Call("close", 1000)
		}()
	})
	return nil
}

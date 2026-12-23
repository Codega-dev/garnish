//go:build js

package voice

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"syscall/js"
)

// Supported reports whether this build can capture microphone audio. The
// browser build captures through Web Audio: getUserMedia opens the
// microphone and an AudioWorklet streams its float samples back to Go.
func Supported() bool { return true }

// workletProcessorJS is the AudioWorklet processor's source, loaded from a
// Blob URL built at capture time so the build serves no extra file. It
// interleaves each render quantum's channels into one Float32Array and,
// batched to roughly 85 ms of audio, posts it to the Go handler on the
// node's port; the worklet runs on the audio rendering thread, off the
// page's main thread.
const workletProcessorJS = `
class VoiceCaptureProcessor extends AudioWorkletProcessor {
  constructor() {
    super();
    this.chunks = [];
    this.count = 0;
  }
  process(inputs) {
    const input = inputs[0];
    if (!input || input.length === 0 || !input[0] || input[0].length === 0) {
      return true;
    }
    const nCh = input.length;
    const n = input[0].length;
    const out = new Float32Array(n * nCh);
    for (let i = 0; i < n; i++) {
      for (let c = 0; c < nCh; c++) {
        out[i * nCh + c] = input[c] ? input[c][i] : 0;
      }
    }
    this.chunks.push(out);
    this.count += out.length;
    if (this.count >= 8192) {
      const merged = new Float32Array(this.count);
      let off = 0;
      for (const chunk of this.chunks) {
        merged.set(chunk, off);
        off += chunk.length;
      }
      this.port.postMessage({ channels: nCh, data: merged });
      this.chunks = [];
      this.count = 0;
    }
    return true;
  }
}
registerProcessor('voice-capture', VoiceCaptureProcessor);
`

// jsCapture is one browser capture session: the microphone stream, the
// audio graph that feeds it to Go, and the samples collected so far.
//
// **invariant:** no js.Func callback blocks — one that waited on a channel
// would stall the page's event loop — so onMessage only appends under a
// mutex and the promise helpers send on buffered channels.
// **invariant:** every js.Func is detached or released exactly once, in
// teardown, after the last sample has been collected.
type jsCapture struct {
	mu       sync.Mutex
	samples  []float32 // interleaved float32, as the worklet posted them
	channels int       // interleaved channel count from the worklet

	actx   js.Value // AudioContext
	stream js.Value // MediaStream
	node   js.Value // AudioWorkletNode
	port   js.Value // the node's MessagePort
	rate   int      // the context's sample rate

	onMsg    js.Func
	onMsgSet bool
	tornDown bool
}

// capture runs one browser microphone session. It opens the microphone,
// wires the worklet, and signals ready once audio flows (or with the
// setup error, in which case nothing is sent on done). On ctx
// cancellation it stops the microphone, closes the audio context,
// releases every js.Func, and delivers the samples converted to the
// transport format on done.
func capture(ctx context.Context, ready chan<- error, done chan<- captureResult) {
	c := &jsCapture{}
	if err := c.setup(); err != nil {
		c.teardown()
		ready <- err
		return
	}
	ready <- nil
	<-ctx.Done()
	c.teardown()
	wav, err := c.result()
	if err != nil {
		done <- captureResult{err: err}
		return
	}
	done <- captureResult{wav: wav}
}

// setup opens the microphone and builds the audio graph. It reports the
// error that prevented audio from flowing; the caller signals ready.
func (c *jsCapture) setup() error {
	nav := js.Global().Get("navigator")
	md := nav.Get("mediaDevices")
	if md.IsUndefined() || md.IsNull() {
		return errors.New("voice: microphone capture needs https (or localhost) — this page cannot reach navigator.mediaDevices")
	}

	stream, err := awaitPromise(md.Call("getUserMedia", js.ValueOf(map[string]any{"audio": true})))
	if err != nil {
		return micError(err)
	}
	c.stream = stream

	ctor := js.Global().Get("AudioContext")
	if ctor.IsUndefined() || ctor.IsNull() {
		ctor = js.Global().Get("webkitAudioContext")
	}
	if ctor.IsUndefined() || ctor.IsNull() {
		return errors.New("voice: this browser has no Web Audio API (no AudioContext)")
	}
	c.actx = ctor.New()
	c.rate = c.actx.Get("sampleRate").Int()

	// The worklet module rides a Blob URL: no new file is served, and the
	// node is the current-generation capture path — the deprecated
	// one-off script node is not what this builds on.
	blob := js.Global().Get("Blob").New(
		[]any{workletProcessorJS},
		js.ValueOf(map[string]any{"type": "text/javascript"}),
	)
	url := js.Global().Get("URL").Call("createObjectURL", blob)
	if _, err := awaitPromise(c.actx.Get("audioWorklet").Call("addModule", url)); err != nil {
		js.Global().Get("URL").Call("revokeObjectURL", url)
		return fmt.Errorf("voice: load the capture worklet: %w", err)
	}
	js.Global().Get("URL").Call("revokeObjectURL", url)

	c.node = js.Global().Get("AudioWorkletNode").New(c.actx, "voice-capture")
	c.port = c.node.Get("port")
	c.onMsg = js.FuncOf(c.onMessage)
	c.onMsgSet = true
	c.port.Set("onmessage", c.onMsg)
	c.actx.Call("createMediaStreamSource", c.stream).Call("connect", c.node)

	// A context born without a user gesture can start suspended; resume
	// it and treat "running" as audio flowing.
	if _, err := awaitPromise(c.actx.Call("resume")); err != nil {
		return fmt.Errorf("voice: start the audio context: %w", err)
	}
	return nil
}

// onMessage is the worklet port's handler: it appends one posted batch to
// the session's samples. It runs on the page's event loop and must not
// block, so it only converts and appends under the mutex.
func (c *jsCapture) onMessage(_ js.Value, args []js.Value) any {
	if len(args) == 0 {
		return nil
	}
	data := args[0].Get("data")
	if data.IsUndefined() || data.IsNull() {
		return nil
	}
	arr := data.Get("data")
	n := arr.Length()
	if n <= 0 {
		return nil
	}
	samples := make([]float32, n)
	for i := 0; i < n; i++ {
		samples[i] = float32(arr.Index(i).Float())
	}
	ch := data.Get("channels").Int()
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.channels == 0 && ch > 0 {
		c.channels = ch
	}
	c.samples = append(c.samples, samples...)
	return nil
}

// teardown stops the microphone and the audio graph and releases every
// js.Func, detaching each before its release so the page can never call a
// released function. Safe to call when setup failed partway, and twice.
func (c *jsCapture) teardown() {
	if c.tornDown {
		return
	}
	c.tornDown = true
	if c.onMsgSet {
		if !c.port.IsUndefined() && !c.port.IsNull() {
			c.port.Set("onmessage", js.Null())
		}
		c.onMsg.Release()
		c.onMsgSet = false
	}
	if !c.stream.IsUndefined() && !c.stream.IsNull() {
		tracks := c.stream.Call("getTracks")
		for i := 0; i < tracks.Length(); i++ {
			tracks.Index(i).Call("stop")
		}
	}
	if !c.actx.IsUndefined() && !c.actx.IsNull() {
		c.actx.Call("close")
	}
}

// result converts the collected samples to the transport format.
// Cancellation is the normal way a recording ends, so a session that never
// received a sample is a valid silent recording rather than an error.
func (c *jsCapture) result() ([]byte, error) {
	c.mu.Lock()
	samples, ch := c.samples, c.channels
	c.samples = nil
	c.mu.Unlock()
	if ch == 0 {
		ch = 1 // no sample ever arrived; an empty mono recording is well-formed
	}
	wav, err := wavMono16kFloat32(samples, c.rate, ch)
	if err != nil {
		return nil, err
	}
	if err := ValidateWAV(wav); err != nil {
		return nil, fmt.Errorf("voice: browser capture produced invalid audio: %w", err)
	}
	return wav, nil
}

// jsReject is a rejected promise's reason, rendered from the DOMException
// the browser standard hands to the catch handler.
type jsReject struct {
	Name    string
	Message string
}

func (e *jsReject) Error() string {
	switch {
	case e.Name != "" && e.Message != "":
		return e.Name + ": " + e.Message
	case e.Name != "":
		return e.Name
	case e.Message != "":
		return e.Message
	}
	return "the browser rejected the request"
}

// micError turns a getUserMedia rejection into something the status line
// can act on: a refused permission says so, and anything else keeps the
// browser's own name and message alongside the likely cause.
func micError(err error) error {
	var rej *jsReject
	if errors.As(err, &rej) && (rej.Name == "NotAllowedError" || rej.Name == "SecurityError") {
		return fmt.Errorf("voice: microphone permission was denied (%s) — allow microphone access for this page, then hold the voice key again", rej)
	}
	return fmt.Errorf("voice: microphone request failed (%v) — check the microphone permission and the selected device", err)
}

// awaitPromise resolves a JavaScript promise on the Go side: the browser
// keeps running while the calling goroutine waits. Both callbacks only
// ever send on a buffered channel and release is immediate, so no
// callback blocks the page's event loop.
func awaitPromise(p js.Value) (js.Value, error) {
	type outcome struct {
		val js.Value
		err error
	}
	ch := make(chan outcome, 1)
	onOK := js.FuncOf(func(_ js.Value, args []js.Value) any {
		var v js.Value
		if len(args) > 0 {
			v = args[0]
		}
		ch <- outcome{val: v}
		return nil
	})
	onErr := js.FuncOf(func(_ js.Value, args []js.Value) any {
		if len(args) > 0 && !args[0].IsUndefined() && !args[0].IsNull() {
			ch <- outcome{err: &jsReject{Name: jsStr(args[0], "name"), Message: jsStr(args[0], "message")}}
			return nil
		}
		ch <- outcome{err: errors.New("voice: the browser rejected the request")}
		return nil
	})
	p.Call("then", onOK)
	p.Call("catch", onErr)
	out := <-ch
	onOK.Release()
	onErr.Release()
	return out.val, out.err
}

// jsStr reads a string property, tolerating its absence or a wrong type.
func jsStr(v js.Value, prop string) string {
	p := v.Get(prop)
	if p.Type() == js.TypeString {
		return p.String()
	}
	return ""
}

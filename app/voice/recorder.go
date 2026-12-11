package voice

import (
	"context"
	"errors"
	"sync"
)

// captureResult is what one finished capture session delivers: a complete
// WAV file (header + data) or the error that ended the session.
type captureResult struct {
	wav []byte
	err error
}

// Recorder captures microphone audio from the default input device. Each
// Start launches one capture goroutine (platform capture keeps its own COM
// apartment there); Stop drains it and returns the recording as a complete
// WAV file in the transport format — 16 kHz mono PCM16, converted from
// whatever the device mix format was. Start and Stop are safe to call from
// the UI goroutine; a second Start while recording is an error.
//
// **invariant:** at most one capture goroutine is live per Recorder —
// Start errors while one is running, and Stop returns only after it exits.
// **invariant:** Recording() is true exactly between a successful Start and
// the next Stop.
type Recorder struct {
	mu   sync.Mutex
	stop context.CancelFunc
	done chan captureResult
}

// NewRecorder returns an idle Recorder.
func NewRecorder() *Recorder { return &Recorder{} }

// Start begins capturing from the default input device in shared
// event-driven mode. It returns once audio is flowing (or with the error
// that prevented it); errors when a capture is already running.
func (r *Recorder) Start() error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.done != nil {
		return errors.New("voice: already recording")
	}
	ctx, cancel := context.WithCancel(context.Background())
	ready := make(chan error, 1)
	done := make(chan captureResult, 1)
	go capture(ctx, ready, done)
	if err := <-ready; err != nil {
		cancel()
		return err
	}
	r.stop, r.done = cancel, done
	return nil
}

// Stop ends the capture and returns the complete WAV file. Errors when no
// capture is running.
func (r *Recorder) Stop() ([]byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.done == nil {
		return nil, errors.New("voice: not recording")
	}
	r.stop()
	res := <-r.done
	r.stop, r.done = nil, nil
	return res.wav, res.err
}

// Recording reports whether a capture is currently running.
func (r *Recorder) Recording() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.done != nil
}

//go:build !windows

package voice

import (
	"context"
	"errors"
)

// Supported reports whether this build can capture microphone audio. Only
// the Windows (WASAPI) backend exists today; consumers hide their voice
// affordances when this is false (no dead controls).
func Supported() bool { return false }

// capture is the non-Windows stub: it refuses to start, so a Recorder on
// this platform errors from Start and never reaches Stop.
func capture(_ context.Context, ready chan<- error, _ chan<- captureResult) {
	ready <- errors.New("voice: audio capture is not supported on this platform")
}

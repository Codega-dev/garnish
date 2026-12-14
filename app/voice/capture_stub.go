//go:build !windows && !js

package voice

import (
	"context"
	"errors"
)

// Supported reports whether this build can capture microphone audio. The
// Windows (WASAPI) and browser (Web Audio) backends exist; consumers hide
// their voice affordances when this is false (no dead controls).
func Supported() bool { return false }

// capture is the platform-less stub: it refuses to start, so a Recorder on
// this platform errors from Start and never reaches Stop.
func capture(_ context.Context, ready chan<- error, _ chan<- captureResult) {
	ready <- errors.New("voice: audio capture is not supported on this platform")
}

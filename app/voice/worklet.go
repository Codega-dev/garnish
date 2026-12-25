package voice

import (
	"crypto/sha256"
	_ "embed"
	"encoding/hex"
)

// captureWorkletSource is the browser capture's AudioWorklet processor. It is
// embedded only to name the served copy by its content.
//
//go:embed voice-capture.js
var captureWorkletSource []byte

// captureWorkletPath is where the web app serves the capture worklet:
// "voice-capture.<hash>.js", where <hash> is the first 12 hex digits of the
// SHA-256 of its bytes. scripts/build-webapp.sh copies the file there under
// the same name. The hash is needed because the server lets browsers cache
// every .js file for a year.
//
// **invariant:** the worklet loads from the app's own origin, never from a
// blob: or data: URL. The page's Content-Security-Policy allows scripts from
// its own origin only, so any other address fails to load.
func captureWorkletPath() string {
	sum := sha256.Sum256(captureWorkletSource)
	return "voice-capture." + hex.EncodeToString(sum[:])[:12] + ".js"
}

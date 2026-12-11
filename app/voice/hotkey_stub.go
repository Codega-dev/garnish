//go:build !windows

package voice

import "errors"

// Hotkey is the non-Windows stub: Start always errors, so consumers (which
// already gate on Supported()) never wire callbacks on this platform.
//
// **invariant:** none — the stub holds no state.
type Hotkey struct{}

// Start refuses on non-Windows platforms.
func (h *Hotkey) Start(onDown, onUp func()) error {
	return errors.New("voice: global hotkey is not supported on this platform")
}

// ActiveCombo returns "" — no hotkey can register on this platform.
func (h *Hotkey) ActiveCombo() string { return "" }

// Stop is a no-op on non-Windows platforms.
func (h *Hotkey) Stop() {}

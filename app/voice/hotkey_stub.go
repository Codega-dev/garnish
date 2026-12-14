//go:build !windows

package voice

import "errors"

// HotkeySupported reports whether this platform has a system-wide hotkey
// to register. Only Windows does; the browser build (and every other
// platform) has none, and the app's in-app hold key covers it there.
func HotkeySupported() bool { return false }

// Hotkey is the non-Windows stub: Start always errors, so consumers (which
// gate on HotkeySupported()) never wire callbacks on this platform.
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

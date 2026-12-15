//go:build windows

package voice

import (
	"errors"
	"fmt"
	"log"
	"runtime"
	"sync"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

var (
	user32               = windows.NewLazySystemDLL("user32.dll")
	procRegisterHotKey   = user32.NewProc("RegisterHotKey")
	procUnregisterHotKey = user32.NewProc("UnregisterHotKey")
	procGetMessageW      = user32.NewProc("GetMessageW")
	procPeekMessageW     = user32.NewProc("PeekMessageW")
	procPostThreadMsgW   = user32.NewProc("PostThreadMessageW")
	procGetAsyncKeyState = user32.NewProc("GetAsyncKeyState")
)

const (
	modControl = 0x0002
	modWin     = 0x0008

	wmHotkey = 0x0312
	wmQuit   = 0x0012

	pmRemove = 0x0001

	vkH = 0x48 // 'H'

	hotkeyID = 1

	releasePollInterval = 25 * time.Millisecond
)

// msg mirrors the Win32 MSG struct for GetMessageW / PeekMessageW.
type msg struct {
	HWnd    uintptr
	Message uint32
	WParam  uintptr
	LParam  uintptr
	Time    uint32
	Pt      struct{ X, Y int32 }
	_       uint32 // lPrivate on modern SDKs; keeps the struct size safe
}

// Hotkey owns a system-wide press-and-hold hotkey. Start registers
// Win+H (falling back to Ctrl+Win+H when Windows has reserved Win+H, e.g.
// for built-in voice typing) on a dedicated locked OS thread and reports
// press/release through the callbacks: onDown fires once when the combo is
// pressed, onUp once when the key is released (detected by polling, since
// WM_HOTKEY only reports presses). Key-repeat WM_HOTKEY messages while held
// are ignored.
//
// **invariant:** between a successful Start and Stop, exactly one message
// loop goroutine is live and the registered combo is described by
// ActiveCombo(); onDown/onUp calls strictly alternate, starting with onDown.
type Hotkey struct {
	mu       sync.Mutex
	combo    string
	threadID uint32
	done     chan struct{}
}

// Start registers the hotkey and begins dispatching onDown/onUp. It returns
// once registration succeeded (or with the error that prevented it). Both
// callbacks run on the hotkey's own goroutine — a slow callback delays
// release detection, so callers should hand heavy work off.
func (h *Hotkey) Start(onDown, onUp func()) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.done != nil {
		return errors.New("voice: hotkey already started")
	}
	type regResult struct {
		combo    string
		threadID uint32
		err      error
	}
	ready := make(chan regResult, 1)
	done := make(chan struct{})
	go func() {
		defer close(done)
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()

		threadID := windows.GetCurrentThreadId()
		combo, err := registerFirstAvailable()
		if err != nil {
			ready <- regResult{err: err}
			return
		}
		defer procUnregisterHotKey.Call(0, hotkeyID)
		ready <- regResult{combo: combo, threadID: threadID}
		messageLoop(onDown, onUp)
	}()
	res := <-ready
	if res.err != nil {
		<-done
		return res.err
	}
	h.combo, h.threadID, h.done = res.combo, res.threadID, done
	log.Printf("voice: global hotkey registered: %s", res.combo)
	return nil
}

// registerFirstAvailable tries Win+H, then Ctrl+Win+H. Windows itself
// reserves Win+H for voice typing on stock installs, so the fallback path
// is the expected one.
func registerFirstAvailable() (string, error) {
	if ok, _, _ := procRegisterHotKey.Call(0, hotkeyID, modWin, vkH); ok != 0 {
		return "Win+H", nil
	}
	ok, _, callErr := procRegisterHotKey.Call(0, hotkeyID, modControl|modWin, vkH)
	if ok != 0 {
		return "Ctrl+Win+H", nil
	}
	return "", fmt.Errorf("voice: RegisterHotKey failed for Win+H and Ctrl+Win+H: %w", callErr)
}

// messageLoop pumps WM_HOTKEY presses and polls for key release. It returns
// when WM_QUIT arrives (from Stop) or GetMessage errors.
func messageLoop(onDown, onUp func()) {
	var m msg
	for {
		ret, _, _ := procGetMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0)
		if int32(ret) <= 0 { // 0 = WM_QUIT, -1 = error
			return
		}
		if m.Message != wmHotkey {
			continue
		}
		// A queued repeat can arrive after the key was already released
		// (we stop pumping while polling); only a physically-down key
		// starts a session.
		if !keyDown(vkH) {
			continue
		}
		onDown()
		quit := pollUntilReleased()
		onUp()
		if quit {
			return
		}
	}
}

// pollUntilReleased waits for the hotkey's key to come up, draining queued
// key-repeat messages so they don't replay as fresh presses. It reports
// whether a WM_QUIT was seen while draining.
func pollUntilReleased() (quit bool) {
	var m msg
	for keyDown(vkH) {
		time.Sleep(releasePollInterval)
		for {
			ret, _, _ := procPeekMessageW.Call(uintptr(unsafe.Pointer(&m)), 0, 0, 0, pmRemove)
			if ret == 0 {
				break
			}
			if m.Message == wmQuit {
				quit = true
			}
		}
	}
	return quit
}

func keyDown(vk uintptr) bool {
	state, _, _ := procGetAsyncKeyState.Call(vk)
	return state&0x8000 != 0
}

// HotkeySupported reports whether this platform has a system-wide hotkey
// to register: Windows does (Win+H, falling back to Ctrl+Win+H).
func HotkeySupported() bool { return true }

// ActiveCombo reports the human-readable combo that registered ("Win+H" or
// "Ctrl+Win+H"), or "" before a successful Start.
func (h *Hotkey) ActiveCombo() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.combo
}

// Stop unregisters the hotkey and ends the message loop. Safe to call when
// not started.
func (h *Hotkey) Stop() {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.done == nil {
		return
	}
	procPostThreadMsgW.Call(uintptr(h.threadID), wmQuit, 0, 0)
	<-h.done
	h.combo, h.threadID, h.done = "", 0, nil
}

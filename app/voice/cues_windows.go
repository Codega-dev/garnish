//go:build windows

package voice

import "golang.org/x/sys/windows"

var (
	kernel32 = windows.NewLazySystemDLL("kernel32.dll")
	procBeep = kernel32.NewProc("Beep")
)

const (
	cueLowHz  = 600
	cueHighHz = 900
	cueMs     = 90
)

// StartCue plays a rising two-tone beep signalling that recording has begun.
// Beep blocks for the tone duration, so the pair plays on its own goroutine.
func StartCue() {
	go func() {
		procBeep.Call(cueLowHz, cueMs)
		procBeep.Call(cueHighHz, cueMs)
	}()
}

// StopCue plays a falling two-tone beep signalling that recording has ended.
func StopCue() {
	go func() {
		procBeep.Call(cueHighHz, cueMs)
		procBeep.Call(cueLowHz, cueMs)
	}()
}

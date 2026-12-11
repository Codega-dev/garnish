//go:build !windows

package voice

// StartCue is a no-op on platforms without audio cue support.
func StartCue() {}

// StopCue is a no-op on platforms without audio cue support.
func StopCue() {}

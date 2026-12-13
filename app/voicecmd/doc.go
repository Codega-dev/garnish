// Package voicecmd turns one spoken command — the voice hotkey held down,
// the pointer wherever it was while the person spoke — into canvas edits or a
// chat message, through one structured question to the model.
//
// A command runs in order: record, transcribe, resolve pointer marks against
// the surface, ask, act on the answer, note the history, publish the final
// event. The controller holds no UI of its own; everything it shows the user
// it reports through Event.
//
// **invariant:** Surface methods are only ever called on the UI goroutine,
// and network calls never are.
package voicecmd

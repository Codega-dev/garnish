// Package voice is the assistant's ears: microphone capture (Recorder, a
// WASAPI shared-mode event-driven recorder on Windows), speech-to-text
// (Transcriber, a client for the server's transcription plugin), and the
// push-to-talk hotkey that frames a spoken command. The package only hears —
// what to do with a transcript is the caller's concern (app/voicecmd turns
// one into canvas edits or a chat message), and the "brain" LLM stays
// wherever mci's lanes put it.
//
// # The client owns the audio format
//
// Everything here produces and requires ONE format: 16 kHz mono signed 16-bit
// PCM (SampleRate / Channels / BitsPerSample). The recorder converts the
// device mix format — typically 48 kHz stereo — before the audio leaves the
// capture goroutine, and ValidateWAV is checked again at every boundary that
// sends audio anywhere.
//
// Converting here rather than server-side is deliberate on two counts. It cuts
// a long recording's upload by 6-12x, and it makes the format a checkable
// precondition: the ASR model does not reject audio whose header lies about
// its rate, it transcribes it as noise, so a wrong format has to be caught
// where something can still name it.
//
// # There is no speech-to-text endpoint
//
// Transcription is reached through the omni server the app already talks to
// (POST /plugin/transcribe), with the key it already holds. There is nothing
// to configure and no second address to keep in step — and Available asks the
// server's chat.models handler whether voice actually works right now, so a
// voice affordance is shown only when it can work.
//
// **invariant:** every WAV this package emits satisfies ValidateWAV, and every
// WAV it sends is checked against it first.
package voice

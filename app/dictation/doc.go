// Package dictation puts what a person says where they write: it records, has the
// server write the recording down word for word, and gives the text to a Target, which
// is the caret of an editor (AtCaret) or of a text field (InField).
//
// A host builds one Controller for each place with a microphone, with a control that
// calls Toggle. One press starts, the next one stops and inserts, Cancel throws away.
//
// What Transcribe answers goes in as it is, apart from white space. Nothing here may
// ask a model to improve it: a model that rewrites speech invents what was not said.
//
// **invariant:** a Target's methods, Config.Transcribe's answers and OnChange run on
// the UI goroutine; recording and transcription never do.
// **invariant:** a recording that failed says so: every session ends with the text in
// its Target, a Problem, or the person's Cancel.
package dictation

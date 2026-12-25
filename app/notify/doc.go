// Package notify carries the shell's transient messages. A message is a
// Note: what it is about (Topic), how loud it is (Kind), and what it says
// (Text). The shell presents Notes as toasts on the main page; a Func is
// the sink a page or command threads its messages through.
//
// Topic names the subject a message is about, as `operation:subject` (for
// example `save:` plus the file path). The shell replaces an earlier Note
// that shares a Topic, so the success of one operation lands on the same
// Topic as its failure and retires it. A Note with an empty Text takes the
// Topic's message away.
//
// **invariant:** every Func method is safe on a nil Func — an unbound
// sink drops the message instead of panicking, so a page wires Notes
// before its shell slot exists without a nil check at each call site.
package notify

// Kind is how loud a Note is. The shell maps it onto the toast severity:
// Warning and Error stay on screen until closed, Info and Success time
// out. Progress shows as Info but stays on screen: it says work is still
// running, so it must last until the work's outcome replaces it on the
// same Topic (or the person closes it).
type Kind int

const (
	Info Kind = iota
	Success
	Warning
	Error
	Progress
)

// Note is one shell message. Topic names what it is about (operation:
// subject); a later Note with the same Topic replaces it. An empty Text
// removes the Topic's message.
type Note struct {
	Topic string
	Kind  Kind
	Text  string
}

// Func is the sink shell messages flow through. Every method is a no-op on
// a nil Func, so an unbound sink is safe to call.
type Func func(Note)

// Info posts an Info Note on topic.
func (f Func) Info(topic, text string) {
	if f == nil {
		return
	}
	f(Note{Topic: topic, Kind: Info, Text: text})
}

// Success posts a Success Note on topic.
func (f Func) Success(topic, text string) {
	if f == nil {
		return
	}
	f(Note{Topic: topic, Kind: Success, Text: text})
}

// Warning posts a Warning Note on topic.
func (f Func) Warning(topic, text string) {
	if f == nil {
		return
	}
	f(Note{Topic: topic, Kind: Warning, Text: text})
}

// Error posts an Error Note on topic.
func (f Func) Error(topic, text string) {
	if f == nil {
		return
	}
	f(Note{Topic: topic, Kind: Error, Text: text})
}

// Progress posts a Progress Note on topic: work is running, and its outcome
// comes on the same topic.
func (f Func) Progress(topic, text string) {
	if f == nil {
		return
	}
	f(Note{Topic: topic, Kind: Progress, Text: text})
}

// Clear removes the message on topic by posting an empty Text Note.
func (f Func) Clear(topic string) {
	if f == nil {
		return
	}
	f(Note{Topic: topic, Kind: Info, Text: ""})
}

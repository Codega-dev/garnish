package dictation

import (
	"slices"
	"unicode"

	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

// AtCaret has the text typed at the caret of ed, or after what is selected. A mark
// shows the place, which stays with its text while the person goes on editing. The text
// goes in once, when it is finished, as one step to undo.
func AtCaret(ed *editors.Editor) Target { return &caretTarget{ed: ed} }

type caretTarget struct {
	ed   *editors.Editor
	mark *editors.InsertionMark
}

func (t *caretTarget) Begin() {
	t.mark = t.ed.MarkInsertion(t.ed.Selection.End(t.ed.Doc), editors.InsertionListening)
}
func (t *caretTarget) Working() { t.mark.SetState(editors.InsertionWorking) }
func (t *caretTarget) Cancel()  { t.remove() }

func (t *caretTarget) remove() {
	if t.mark != nil {
		t.mark.Remove()
	}
}

func (t *caretTarget) Write(text string) bool {
	return t.mark.Insert(apart(t.mark.Neighbors, text))
}

// InField has the text put at the caret of a text field. When the person changes the
// field meanwhile, it goes to where the caret is then.
func InField(field *inputs.TextInput) Target { return &fieldTarget{field: field} }

type fieldTarget struct {
	field *inputs.TextInput
	at    int
	was   string // the field's text at the start
}

func (t *fieldTarget) Begin()   { t.at, t.was = t.field.CaretPosition(), t.field.Text() }
func (t *fieldTarget) Working() {}
func (t *fieldTarget) Cancel()  {}

func (t *fieldTarget) Write(text string) bool {
	if t.field.ReadOnlyEffective() {
		return false
	}
	now, at := []rune(t.field.Text()), t.at
	if string(now) != t.was {
		at = min(t.field.CaretPosition(), len(now))
	}
	put := []rune(apart(func() (before, after rune) {
		if at > 0 {
			before = now[at-1]
		}
		if at < len(now) {
			after = now[at]
		}
		return before, after
	}, text))
	t.field.SetText(string(slices.Concat(now[:at], put, now[at:])))
	t.field.SetSelection(at+len(put), at+len(put))
	return true
}

// apart puts a space on each side of text where it would run into a word there.
func apart(neighbors func() (before, after rune), text string) string {
	before, after := neighbors()
	if before != 0 && !unicode.IsSpace(before) && !unicode.Is(unicode.Ps, before) && !unicode.Is(unicode.Pi, before) {
		text = " " + text
	}
	if unicode.IsLetter(after) || unicode.IsDigit(after) {
		text += " "
	}
	return text
}

package cards

import (
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/theme"
)

// AnnotationNote is the note box a design view opens on a mark: a caption
// naming the mark ("Note N", plus the scope on the page view), one text
// input and a row with Remove and Save. It is the body of the popover the
// annotator anchors at the mark's badge; each design view owns one
// instance, and the controls are looked up from the card, never from the
// window root, so the two instances cannot collide.
//
// The card only reports what the person did — Save (the button or Enter),
// Remove, Escape — and the annotator decides what each means for the mark.
//
// **invariant:** Remove is present only for a stored note (SetNote with
// stored true); a new, unsaved mark shows Save alone.
type AnnotationNote struct {
	*core.BaseWidget

	caption *inputs.Label
	text    *inputs.TextInput
	remove  *inputs.Button
	save    *inputs.Button

	onSave   func()
	onRemove func()
	onEscape func()
}

// annotationNoteWidthMult is the note box's reading width: the popover
// sizes its paper from the card's natural width, which a text input alone
// would leave narrow.
const annotationNoteWidthMult = 60

// annotationNotePadMult is the card's own inset from the popover paper.
const annotationNotePadMult = 2

// NewAnnotationNote constructs the note box: Build installs the declared
// tree, then the controls are resolved from the card and wired.
func NewAnnotationNote() *AnnotationNote {
	n := &AnnotationNote{BaseWidget: core.NewBaseWidget("annotation-note")}
	n.SetSelf(n)
	n.Build()
	tk := theme.Active().Tokens
	n.Hints.Min.W = tk.Space(annotationNoteWidthMult)
	n.Hints.Max.W = tk.Space(annotationNoteWidthMult)
	// The popover insets its body vertically only; the card pads itself
	// so the text does not run into the paper's corners.
	if vl, ok := n.LayoutEngine().(*layout.VerticalLayout); ok {
		pad := tk.Space(annotationNotePadMult)
		vl.InnerPadding = render.Box{Left: pad, Right: pad, Top: pad, Bottom: pad}
	}
	n.caption, _ = core.FindByID(n, "note-caption").(*inputs.Label)
	n.text, _ = core.FindByID(n, "note-text").(*inputs.TextInput)
	n.remove, _ = core.FindByID(n, "note-remove").(*inputs.Button)
	n.save, _ = core.FindByID(n, "note-save").(*inputs.Button)
	if n.text != nil {
		n.text.SubscribeSubmitted(func() { fire(n.onSave) })
	}
	if n.save != nil {
		n.save.SubscribeClicked(func() { fire(n.onSave) })
	}
	if n.remove != nil {
		n.remove.SubscribeClicked(func() { fire(n.onRemove) })
	}
	// Escape reaches the card by bubbling: the text input holds the focus
	// and leaves Escape unhandled, and the popover has no keyboard of its
	// own, so the card is the owner that turns it into a discard.
	n.OnKeyDown = func(ev *core.KeyEvent) {
		if ev.Key == core.KeyEscape {
			ev.Handled = true
			fire(n.onEscape)
		}
	}
	return n
}

// SetOnSave registers what Save and Enter do.
func (n *AnnotationNote) SetOnSave(fn func()) { n.onSave = fn }

// SetOnRemove registers what Remove does.
func (n *AnnotationNote) SetOnRemove(fn func()) { n.onRemove = fn }

// SetOnEscape registers what Escape does.
func (n *AnnotationNote) SetOnEscape(fn func()) { n.onEscape = fn }

// SetNote shows one note: the caption, its text and, for a stored note,
// Remove.
func (n *AnnotationNote) SetNote(caption, text string, stored bool) {
	if n.caption != nil {
		n.caption.SetText(caption)
	}
	if n.text != nil {
		n.text.SetText(text)
		n.text.SetCaretPosition(len([]rune(text)))
	}
	if n.remove != nil {
		n.remove.Base().SetVisible(stored)
	}
	n.Repaint()
}

// Caption returns the caption the box shows.
func (n *AnnotationNote) Caption() string {
	if n.caption == nil {
		return ""
	}
	return n.caption.Text
}

// Text returns the typed note, trimmed.
func (n *AnnotationNote) Text() string {
	if n.text == nil {
		return ""
	}
	return strings.TrimSpace(n.text.Text())
}

// SetText replaces the typed note.
func (n *AnnotationNote) SetText(s string) {
	if n.text != nil {
		n.text.SetText(s)
	}
}

// Input returns the text input the keyboard focus goes to.
func (n *AnnotationNote) Input() *inputs.TextInput { return n.text }

// RemoveShown reports whether Remove is present.
func (n *AnnotationNote) RemoveShown() bool {
	return n.remove != nil && n.remove.Base().IsVisible()
}

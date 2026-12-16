package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// BeforeAfterPair is the declared body of a staged before/after pair:
// the note, label, before container and after slot. The pair's two
// sides are declared containers filled with SetContent from the row;
// until a row fills them they show their honest EmptyState children.
type BeforeAfterPair struct {
	*inputs.Container
}

// NewBeforeAfterPair builds the pair card and declares its children.
func NewBeforeAfterPair(id string) *BeforeAfterPair {
	p := &BeforeAfterPair{Container: inputs.NewContainer(id)}
	p.Build()
	return p
}

// pairWidgetOf finds one of the pair's declared widgets by id.
func pairWidgetOf[T any](p *BeforeAfterPair, id string) T {
	if w := core.FindByID(p, id); w != nil {
		if v, ok := w.(T); ok {
			return v
		}
	}
	var zero T
	return zero
}

// Note returns the pair's no-component note.
func (p *BeforeAfterPair) Note() *inputs.Label {
	return pairWidgetOf[*inputs.Label](p, p.ID()+"-note")
}

// BeforeLabel returns the before side's caption label.
func (p *BeforeAfterPair) BeforeLabel() *inputs.Label {
	return pairWidgetOf[*inputs.Label](p, p.ID()+"-before-label")
}

// Before returns the before side's container.
func (p *BeforeAfterPair) Before() *inputs.Container {
	return pairWidgetOf[*inputs.Container](p, p.ID()+"-before")
}

// AfterLabel returns the after side's caption label.
func (p *BeforeAfterPair) AfterLabel() *inputs.Label {
	return pairWidgetOf[*inputs.Label](p, p.ID()+"-after-label")
}

// After returns the after side's container.
func (p *BeforeAfterPair) After() *inputs.Container {
	return pairWidgetOf[*inputs.Container](p, p.ID()+"-after")
}

// AfterNote returns the no-fix note.
func (p *BeforeAfterPair) AfterNote() *inputs.Label {
	return pairWidgetOf[*inputs.Label](p, p.ID()+"-after-note")
}

// DropsNote returns the drops note.
func (p *BeforeAfterPair) DropsNote() *inputs.Label {
	return pairWidgetOf[*inputs.Label](p, p.ID()+"-drops-note")
}

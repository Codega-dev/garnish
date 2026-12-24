package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

// The declared pair shape: children in order, the step-3 visibility,
// and honest EmptyState children in the before and after containers.
func TestBeforeAfterPairDeclared(t *testing.T) {
	p := NewBeforeAfterPair("p")
	want := []string{"p-note", "p-before-label", "p-before", "p-after-label", "p-after", "p-after-note"}
	if got := len(p.Children()); got != len(want) {
		t.Fatalf("pair declared %d children, want %d", got, len(want))
	}
	for i, id := range want {
		if p.Children()[i].ID() != id {
			t.Errorf("child %d = %q, want %q", i, p.Children()[i].ID(), id)
		}
	}
	if p.Note() == nil || p.Note().IsVisible() {
		t.Error("the no-component note should start hidden")
	}
	if p.BeforeLabel() == nil || !p.BeforeLabel().IsVisible() {
		t.Error("the before label should start visible")
	}
	if p.Before() == nil || !p.Before().IsVisible() {
		t.Error("the before container should start visible")
	}
	if p.AfterLabel() == nil || p.AfterLabel().IsVisible() {
		t.Error("the after label should start hidden")
	}
	if p.After() == nil || p.After().IsVisible() {
		t.Error("the after container should start hidden")
	}
	if p.AfterNote() == nil || p.AfterNote().IsVisible() {
		t.Error("the no-fix note should start hidden")
	}
	for _, side := range []*inputs.Container{p.Before(), p.After()} {
		if side == nil {
			t.Fatal("a side container is missing")
		}
		if got := len(side.Children()); got != 1 {
			t.Fatalf("side %s holds %d children, want the declared EmptyState", side.ID(), got)
		}
		if _, ok := side.Children()[0].(*inputs.EmptyState); !ok {
			t.Errorf("side %s child %s is %T, want *inputs.EmptyState", side.ID(), side.Children()[0].ID(), side.Children()[0])
		}
	}
}

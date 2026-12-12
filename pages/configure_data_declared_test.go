package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func TestColumnActionFormIsDeclared(t *testing.T) {
	f := NewColumnActionForm()
	var got []string
	for _, c := range f.Children() {
		got = append(got, c.ID())
	}
	want := []string{"colaction-label", "colaction-icon"}
	if len(got) != len(want) {
		t.Fatalf("children = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("child %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestColumnFuncFormIsDeclared(t *testing.T) {
	f := NewColumnFuncForm()
	var got []string
	for _, c := range f.Children() {
		got = append(got, c.ID())
	}
	want := []string{"colfunc-fn", "colfunc-args", "colfunc-note"}
	if len(got) != len(want) {
		t.Fatalf("children = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("child %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestAddComputedColumnButtonIsDeclared(t *testing.T) {
	ct := NewConfigureBinding()
	// before any target set: AddComputedCol sibling right after AddActionCol
	step, _ := core.FindByID(ct, "ColumnsBody").(*inputs.Container)
	if step == nil {
		t.Fatal("ColumnsBody missing")
	}
	at, after := -1, -1
	for i, ch := range step.Children() {
		switch ch.ID() {
		case "AddComputedCol":
			at = i
		case "AddActionCol":
			after = i
		}
	}
	if at < 0 || after < 0 || at != after+1 {
		t.Errorf("AddComputedCol should sit right after AddActionCol: at=%d after=%d", at, after)
	}
	if btn, _ := core.FindByID(ct, "AddComputedCol").(*inputs.Button); btn == nil || btn.Base().IsVisible() {
		t.Error("AddComputedCol must be hidden initially")
	}
	// wire twice leaves exactly one
	ct.wireAddComputedColumn()
	ct.wireAddComputedColumn()
	count := 0
	for _, ch := range step.Children() {
		if ch.ID() == "AddComputedCol" {
			count++
		}
	}
	if count != 1 {
		t.Errorf("AddComputedCol count after re-wire = %d, want 1", count)
	}
}
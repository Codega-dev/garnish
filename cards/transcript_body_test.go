package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
)

func TestTranscriptBody_SwapsStatusForEditor(t *testing.T) {
	b := NewTranscriptBody("runs-transcript-body")
	if got := childrenIDs(b); got != "runs-transcript-body-status runs-transcript-body-editor" {
		t.Fatalf("children = %q, want runs-transcript-body-status runs-transcript-body-editor", got)
	}
	if got := visibleIDs(b); got != "runs-transcript-body-status" {
		t.Fatalf("visible before = %q, want runs-transcript-body-status", got)
	}
	b.ShowError("Could not read /runs/r3.txt: boom")
	if got := visibleIDs(b); got != "runs-transcript-body-status" {
		t.Fatalf("visible after error = %q, want runs-transcript-body-status", got)
	}
	if b.status.Text != "Could not read /runs/r3.txt: boom" {
		t.Fatalf("status text = %q", b.status.Text)
	}
	b.ShowText("line one\nline two")
	if got := visibleIDs(b); got != "runs-transcript-body-editor" {
		t.Fatalf("visible after text = %q, want runs-transcript-body-editor", got)
	}
	if b.editor.Source() != "line one\nline two" {
		t.Fatalf("editor source = %q", b.editor.Source())
	}
}

func childrenIDs(w core.Widget) string {
	var out []string
	for _, ch := range w.Children() {
		out = append(out, ch.ID())
	}
	return joinIDs(out)
}

func visibleIDs(w core.Widget) string {
	var out []string
	for _, ch := range w.Children() {
		if ch.Base().IsVisible() {
			out = append(out, ch.ID())
		}
	}
	return joinIDs(out)
}

func joinIDs(ids []string) string {
	s := ""
	for i, id := range ids {
		if i > 0 {
			s += " "
		}
		s += id
	}
	return s
}

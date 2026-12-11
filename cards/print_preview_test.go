package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/print"
)

// previewDoc builds a three-block tree that paginates to two 200px sheets
// (80+80 fit the first, 80 takes the second).
func previewDoc() core.Widget {
	root := inputs.NewContainer("doc")
	root.SetLayout(layout.NewVerticalLayout(0))
	for i, h := range []int{80, 80, 80} {
		l := inputs.NewLabel(string(rune('a'+i)), "block")
		l.Wrap = true
		l.SetFixedSize(200, h)
		root.AddChild(l)
	}
	return root
}

func previewSpec() print.PageSpec { return print.PageSpec{PageW: 200, PageH: 200, DPI: 96} }

// TestPrintPreviewEmpty covers the fresh widget: no document, pager reads
// "No pages", both directions disabled.
func TestPrintPreviewEmpty(t *testing.T) {
	useLightTheme()
	p := NewPrintPreview("pp")
	if p.PageCount() != 0 || p.CurrentPage() != 0 {
		t.Fatalf("count=%d current=%d, want 0/0", p.PageCount(), p.CurrentPage())
	}
	if p.PageText() != "No pages" {
		t.Errorf("pager = %q, want %q", p.PageText(), "No pages")
	}
	if p.prev.Enabled || p.next.Enabled {
		t.Error("both buttons must be disabled when empty")
	}
	p.Next()
	p.Prev() // clamped no-ops must not panic
	if p.CurrentPage() != 0 {
		t.Error("navigation on empty preview must stay at 0")
	}
}

// TestPrintPreviewNavigates covers the pager contract: first sheet shown,
// Next/Prev walk with clamped ends, caption and enables track the index.
func TestPrintPreviewNavigates(t *testing.T) {
	useLightTheme()
	p := NewPrintPreview("pp")
	p.SetDocument(previewDoc(), previewSpec(), print.Options{})
	if p.PageCount() != 2 {
		t.Fatalf("pages = %d, want 2", p.PageCount())
	}
	if p.CurrentPage() != 1 || p.PageText() != "1 of 2" {
		t.Errorf("at %d %q, want 1 %q", p.CurrentPage(), p.PageText(), "1 of 2")
	}
	if p.prev.Enabled || !p.next.Enabled {
		t.Error("first sheet: prev disabled, next enabled")
	}
	if p.sheet.Source == nil {
		t.Error("first sheet has no image")
	}
	first := p.sheet.Source

	p.Next()
	if p.CurrentPage() != 2 || p.PageText() != "2 of 2" {
		t.Errorf("at %d %q, want 2 %q", p.CurrentPage(), p.PageText(), "2 of 2")
	}
	if !p.prev.Enabled || p.next.Enabled {
		t.Error("last sheet: prev enabled, next disabled")
	}
	if p.sheet.Source == nil || p.sheet.Source == first {
		t.Error("second sheet must show a different image")
	}

	p.Next() // clamped at the end
	if p.CurrentPage() != 2 {
		t.Error("Next past the end must stay")
	}
	p.Prev()
	p.Prev() // clamped at the start
	if p.CurrentPage() != 1 {
		t.Error("Prev past the start must stay")
	}
}

// TestPrintPreviewSetDocumentResets covers re-rendering: a new document
// replaces the sheets and returns to the first one.
func TestPrintPreviewSetDocumentResets(t *testing.T) {
	useLightTheme()
	p := NewPrintPreview("pp")
	p.SetDocument(previewDoc(), previewSpec(), print.Options{})
	p.Next()
	single := inputs.NewLabel("solo", "one")
	p.SetDocument(single, previewSpec(), print.Options{})
	if p.PageCount() != 1 || p.CurrentPage() != 1 {
		t.Errorf("count=%d current=%d, want 1/1 after reset", p.PageCount(), p.CurrentPage())
	}
	if p.PageText() != "1 of 1" {
		t.Errorf("pager = %q, want %q", p.PageText(), "1 of 1")
	}
}

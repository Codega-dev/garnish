package pages

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/print"
)

func TestWikiPDFFilename(t *testing.T) {
	cases := map[string]string{
		"":                "wiki.pdf",
		"getting-started": "getting-started.pdf",
		"guide/intro":     "guide-intro.pdf",
		"a\\b":            "a-b.pdf",
		"  notes  ":       "notes.pdf",
		"report.pdf":      "report.pdf",
		"REPORT.PDF":      "REPORT.PDF",
	}
	for in, want := range cases {
		if got := wikiPDFFilename(in); got != want {
			t.Errorf("wikiPDFFilename(%q) = %q, want %q", in, got, want)
		}
	}
}

func wikiTestViewer(t *testing.T, w *Wiki, src string) *editors.Editor {
	t.Helper()
	raw := core.FindByID(w, "wiki-viewer")
	ed, ok := raw.(*editors.Editor)
	if !ok || ed == nil {
		t.Fatalf("wiki tree has no wiki-viewer editor")
	}
	ed.Reload(src)
	return ed
}

// TestWikiBuildPrintDropsNav guards the paper composition: the print tree
// carries the body alone, and the screen tree keeps its nav afterwards.
func TestWikiBuildPrintDropsNav(t *testing.T) {
	w2 := NewWiki()
	ed := wikiTestViewer(t, w2, "# Intro\n\nHello.")
	w2.curSlug = "guide/intro"
	_ = ed

	paper := w2.BuildPrint()
	if paper == nil {
		t.Fatalf("BuildPrint returned nil for a non-empty page")
	}
	if core.FindByID(paper, "SidebarScroll") != nil {
		t.Errorf("paper tree carries SidebarScroll — nav must be dropped")
	}
	if core.FindByID(paper, "wikiTree") != nil {
		t.Errorf("paper tree carries wikiTree - nav must be dropped")
	}
	if core.FindByID(paper, "wiki-pdfbar") != nil {
		t.Errorf("paper tree carries the toolbar — chrome must be dropped")
	}
	// Screen tree untouched.
	if core.FindByID(w2, "SidebarScroll") == nil {
		t.Errorf("BuildPrint mutated the screen tree: SidebarScroll gone")
	}
	if got := w2.printSource(); !strings.Contains(got, "Hello") {
		t.Errorf("screen source changed by BuildPrint: %q", got)
	}
}

// TestWikiBuildPrintKeepsBody covers the content contract: the paper editor
// holds the same markdown the viewer shows.
func TestWikiBuildPrintKeepsBody(t *testing.T) {
	w := NewWiki()
	wikiTestViewer(t, w, "# Title\n\nBody text here.")
	body, ok := core.FindByID(w.BuildPrint(), "wiki-print-viewer").(*editors.Editor)
	if !ok || body == nil {
		t.Fatalf("paper tree has no wiki-print-viewer editor")
	}
	if !strings.Contains(body.Source(), "Body text here.") {
		t.Errorf("paper body = %q, want viewer markdown", body.Source())
	}
}

// TestWikiBuildPrintEmptyIsNil covers the empty page: no paper, so the
// saver reports "Nothing to print" instead of writing a blank PDF.
func TestWikiBuildPrintEmptyIsNil(t *testing.T) {
	w := NewWiki()
	if got := w.BuildPrint(); got != nil {
		t.Errorf("BuildPrint on empty viewer = %v, want nil", got)
	}
	if msg := w.writeWikiPDFResult(filepath.Join(t.TempDir(), "x.pdf")); msg != "Nothing to print." {
		t.Errorf("empty save message = %q, want Nothing to print.", msg)
	}
}

// TestWikiPDFToolbarInstallsOnce covers the programmatic bar: one Save
// button above the viewer no matter how often Wire-time setup reruns.
func TestWikiPDFToolbarInstallsOnce(t *testing.T) {
	w := NewWiki()
	w.ensureWikiPDFToolbar()
	w.ensureWikiPDFToolbar()
	count := 0
	var walk func(n core.Widget)
	walk = func(n core.Widget) {
		if n == nil {
			return
		}
		if n.ID() == "wiki-pdf-save" {
			count++
		}
		for _, c := range n.Children() {
			walk(c)
		}
	}
	walk(w)
	if count != 1 {
		t.Fatalf("found %d wiki-pdf-save buttons, want exactly 1", count)
	}
	host, ok := core.FindByID(w, "Container1").(*inputs.Container)
	if !ok || host == nil {
		t.Fatalf("Container1 missing")
	}
	kids := host.Children()
	if len(kids) == 0 || kids[0].ID() != "wiki-pdfbar" {
		t.Fatalf("toolbar is not the first child of Container1")
	}
}

// TestWikiPDFSaveRoundTrip covers the vector write: a short page produces a
// real %PDF file through the same pipeline the button uses.
func TestWikiPDFSaveRoundTrip(t *testing.T) {
	w := NewWiki()
	wikiTestViewer(t, w, "# Hello\n\nShort page.")
	w.ensureWikiPDFToolbar()
	out := filepath.Join(t.TempDir(), "hello.pdf")
	if msg := w.writeWikiPDFResult(out); !strings.HasPrefix(msg, "Saved ") {
		t.Fatalf("save message = %q", msg)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read pdf: %v", err)
	}
	if !strings.HasPrefix(string(raw), "%PDF-") {
		t.Errorf("output missing %%PDF header")
	}
}

// TestWikiPDFVectorTextIsSelectable guards the document-style contract: body
// text must land in the PDF as embedded text (Identity-H + ToUnicode), never
// as raster images. A text-only page must not contain a JPEG XObject.
func TestWikiPDFVectorTextIsSelectable(t *testing.T) {
	w := NewWiki()
	wikiTestViewer(t, w, "# Hello\n\nA paragraph with a [link](https://example.com).\n\n- one\n- two\n\n```\ncode()\n```\n")
	out := filepath.Join(t.TempDir(), "text.pdf")
	if msg := w.writeWikiPDFResult(out); !strings.HasPrefix(msg, "Saved ") {
		t.Fatalf("save message = %q", msg)
	}
	raw, err := os.ReadFile(out)
	if err != nil {
		t.Fatalf("read pdf: %v", err)
	}
	body := string(raw)
	if !strings.Contains(body, "/Identity-H") {
		t.Errorf("vector PDF has no Identity-H font: body text is not embedded as text")
	}
	if !strings.Contains(body, "ToUnicode") {
		t.Errorf("vector PDF has no ToUnicode map: text is not selectable")
	}
	if strings.Contains(body, "/DCTDecode") {
		t.Errorf("text-only page embedded a JPEG XObject: prose was rasterised")
	}
}

// TestWikiPDFUsesForPrintContract covers the pipeline wiring: the document
// paginates the BuildPrint tree, never the screen tree with its sidebar.
func TestWikiPDFUsesForPrintContract(t *testing.T) {
	w := NewWiki()
	wikiTestViewer(t, w, "# Paged\n\nContent.")
	if got := print.ForPrint(w); got == core.Widget(w) {
		t.Errorf("ForPrint returned the screen tree; want the BuildPrint composition")
	}
}

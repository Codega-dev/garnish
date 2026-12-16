package pages

import (
	"fmt"
	"os"
	"strings"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/files"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/print"
	"github.com/ricochet2200/glimmer/theme"
)

// Wiki PDF export: toolbar button plus the paper composition.
//
// **invariant:** BuildPrint never mutates the screen children; it builds a
// fresh print-dedicated tree from the viewer's current source, so the
// screen stays interactive while the print pipeline measures the paper tree.

// wikiPDFSaveEnv names the wiki PDF export's own scripted override: when
// set, the PDF is written to that path instead of opening the save picker.
const wikiPDFSaveEnv = "GARNISH_WIKI_PDF"

// BuildPrint implements print.Builder: the paper composition drops the
// sidebar nav and toolbar and keeps the viewer body alone.
func (w *Wiki) BuildPrint() core.Widget {
	src := w.printSource()
	if strings.TrimSpace(src) == "" {
		return nil
	}
	root := inputs.NewContainer("wiki-print-root")
	root.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	body := editors.NewEditorFromSource("wiki-print-viewer", src,
		editors.MarkdownFlavor{OnLoadImage: w.loadImage})
	body.SetEditable(false)
	// hand-compose: dynamic print-dedicated composition has no .glimmer.go by design 2026-09-16
	root.AddChild(body)
	return root
}

// printSource returns the viewer's current markdown, or "" when the viewer
// is absent (fresh Wiki without Wire, or a test tree).
func (w *Wiki) printSource() string {
	if w == nil {
		return ""
	}
	raw := core.FindByID(w, "wiki-viewer")
	if raw == nil {
		return ""
	}
	ed, ok := raw.(*editors.Editor)
	if !ok {
		return ""
	}
	return ed.Source()
}

// wikiPDFFilename maps a page slug to a save dialog default name.
func wikiPDFFilename(slug string) string {
	s := strings.TrimSpace(slug)
	s = strings.ReplaceAll(s, "/", "-")
	s = strings.ReplaceAll(s, "\\", "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "wiki.pdf"
	}
	if strings.HasSuffix(strings.ToLower(s), ".pdf") {
		return s
	}
	return s + ".pdf"
}

// pdfFileFilters is the save dialog filter list for PDF export.
func pdfFileFilters() []files.FileFilter {
	return []files.FileFilter{
		{Label: "PDF (*.pdf)", Patterns: []string{"*.pdf"}},
		{Label: "All files (*)", Patterns: nil},
	}
}

// ensureWikiPDFToolbar installs the Save to PDF button on the shared bar.
func (w *Wiki) ensureWikiPDFToolbar() {
	bar := w.wikiBar()
	if bar == nil {
		return
	}
	if core.FindByID(w, "wiki-pdf-save") != nil {
		return
	}
	save := inputs.NewButton("wiki-pdf-save", "Save to PDF")
	save.SetVariant(theme.ButtonText)
	save.SubscribeClicked(func() { w.saveWikiPDF() })
	// hand-compose: dynamic programmatic toolbar button, installed once by whoever arrives first 2026-09-16
	bar.AddChild(save)
	w.wikiStatusLabel(bar)
}

// saveWikiPDF writes the current page to a PDF via the picker, or to the
// scripted-override path when the env var is set.
func (w *Wiki) saveWikiPDF() {
	if path := strings.TrimSpace(os.Getenv(wikiPDFSaveEnv)); path != "" {
		w.setWikiPDFStatus(w.writeWikiPDFResult(path))
		return
	}
	openFilePickerWithFilters(w, "Save wiki page as PDF",
		wikiPDFFilename(w.curSlug), "", pdfFileFilters(), func(path string) {
			if path == "" {
				return
			}
			w.setWikiPDFStatus(w.writeWikiPDFResult(path))
		})
}

// writeWikiPDFResult renders the paper tree to path as a vector PDF — text
// stays selectable — and reports the outcome.
func (w *Wiki) writeWikiPDFResult(path string) string {
	if strings.TrimSpace(w.printSource()) == "" {
		return "Nothing to print."
	}
	if !strings.HasSuffix(strings.ToLower(path), ".pdf") {
		path += ".pdf"
	}
	spec := print.A4()
	opts := print.Options{}
	opts.Footer = func(ctx print.PageContext) core.Widget {
		l := inputs.NewLabel(fmt.Sprintf("wiki-pdf-footer-%d", ctx.Page),
			fmt.Sprintf("Page %d of %d", ctx.Page, ctx.Total))
		l.Typography = theme.UITextStyleCaption
		return l
	}
	// The print tree is a fresh, unfocused, unselected editor, so no
	// interactive chrome (caret, selection, scrollbar, find bar, gutter
	// popups) reaches the paper.
	doc, err := print.RenderVectorDocument(w, spec, opts)
	if err != nil {
		return "Nothing to print."
	}
	f, err := os.Create(path)
	if err != nil {
		return "Couldn't save PDF: " + err.Error()
	}
	defer f.Close()
	if err := print.WriteVectorPDF(f, doc); err != nil {
		return "Couldn't save PDF: " + err.Error()
	}
	return fmt.Sprintf("Saved %s (vector, selectable text).", path)
}

// setWikiPDFStatus reports the save outcome when the bar is installed.
func (w *Wiki) setWikiPDFStatus(text string) {
	raw := core.FindByID(w, "wiki-pdf-status")
	if l, ok := raw.(*inputs.Label); ok && l != nil {
		l.SetText(text)
	}
}

package wikipage

import (
	"bytes"
	"errors"
	"io/fs"
	"path"
	"strings"

	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/print"
	"github.com/ricochet2200/glimmer/theme"
)

const pdfTopic = "wiki-pdf"

// savePDF saves the page in front as a PDF: the server's, made from the saved
// page, or one drawn here from the text in the tab when that is not saved or
// the server makes none.
func (p *Page) savePDF() {
	file := p.active
	ed := p.docs.EditorAt(file)
	if ed == nil {
		return
	}
	if ed.IsDirty() {
		p.drawPDF(file, ed)
		return
	}
	if mayPrintInPart(ed) {
		d := wikifs.Printed{Path: file}
		if isFolderPage(file) && path.Dir(file) != "/" {
			d = wikifs.Printed{Folder: path.Dir(file)}
		}
		p.choosePrint(d, func() { p.serverPDF(file, ed) })
		return
	}
	p.serverPDF(file, ed)
}

func (p *Page) serverPDF(file string, ed *editors.Editor) {
	view := p.view
	p.opts.Notify.Progress(pdfTopic, "Making the PDF…")
	view.PDF(file, func(name string, data []byte, err error) {
		switch {
		case err == nil:
			p.keepPDF(name, data)
		case errors.Is(err, fs.ErrPermission), errors.Is(err, wikifs.ErrServerSwitched):
			p.opts.Notify.Error(pdfTopic, "The PDF was not made: "+plain(err))
		case p.docs.EditorAt(file) == ed:
			p.drawPDF(file, ed)
		default:
			p.opts.Notify.Error(pdfTopic, "The PDF was not made: "+plain(err))
		}
	})
}

// saveGuidePDF saves a guide as a PDF, as its pages are saved: all of it, or the pages
// that the person chooses when its own page allows that.
func (p *Page) saveGuidePDF(g wikifs.Guide) {
	p.choosePrint(wikifs.Printed{Guide: g}, func() { p.wholeGuidePDF(g) })
}

func (p *Page) wholeGuidePDF(g wikifs.Guide) {
	p.opts.Notify.Progress(pdfTopic, "Making the PDF of “"+g.Title+"”…")
	p.view.GuidePDF(g, func(name string, data []byte, err error) {
		if err != nil {
			p.opts.Notify.Error(pdfTopic, "The PDF was not made: "+plain(err))
			return
		}
		p.keepPDF(name, data)
	})
}

func (p *Page) keepPDF(name string, data []byte) {
	if !strings.HasSuffix(strings.ToLower(name), ".pdf") {
		name += ".pdf"
	}
	name = strings.NewReplacer("/", "-", "\\", "-", ":", "-").Replace(name)
	save := p.opts.SaveFile
	if save == nil {
		save = p.saveFile
	}
	p.opts.Notify.Clear(pdfTopic)
	save(name, data, func(err error) {
		if err != nil {
			p.opts.Notify.Error(pdfTopic, "The PDF was not saved: "+err.Error())
			return
		}
		p.opts.Notify.Success(pdfTopic, "Saved "+name)
	})
}

// drawPDF draws the text of an editor on A4 sheets, as vectors with selectable
// text.
func (p *Page) drawPDF(file string, ed *editors.Editor) {
	doc, err := print.RenderVectorDocument(&printed{BaseWidget: core.NewBaseWidget("wiki-print"), ed: ed}, print.A4(), print.Options{
		Footer: func(ctx print.PageContext) core.Widget {
			l := inputs.NewLabel("wiki-print-footer-"+itoa(ctx.Page), "Page "+itoa(ctx.Page)+" of "+itoa(ctx.Total))
			l.Typography = theme.UITextStyleCaption
			return l
		},
	})
	var buf bytes.Buffer
	if err == nil {
		err = print.WriteVectorPDF(&buf, doc)
	}
	if err != nil {
		p.opts.Notify.Error(pdfTopic, "The PDF was not made: "+err.Error())
		return
	}
	p.keepPDF(p.PageTitle(file), buf.Bytes())
}

// printed is a page as it is printed: its text alone, in an editor of its own,
// so that no caret, selection or control reaches the paper.
type printed struct {
	*core.BaseWidget
	ed *editors.Editor
}

// BuildPrint implements print.Builder.
func (w *printed) BuildPrint() core.Widget {
	fl, _ := w.ed.Flavor.(editors.MarkdownFlavor)
	body := editors.NewEditorFromSource("wiki-print-body", w.ed.Source(),
		editors.MarkdownFlavor{OnLoadImage: fl.OnLoadImage, FrontMatter: true, IconLookup: fl.IconLookup})
	body.SetEditable(false)
	return body
}

package wikipage

import (
	"errors"

	"example.com/garnish/app/wikifs"
	"github.com/ricochet2200/glimmer/editors"
)

// mayPrintInPart reports whether the page in ed lets a print leave parts out.
func mayPrintInPart(ed *editors.Editor) bool {
	v, ok := ed.Meta().Get("partial")
	return ok && v.Kind == editors.MetaBool && v.Bool
}

// choosePrint asks what of d to print when d allows that, and has whole print all of it
// when it does not, or when the server cannot say.
func (p *Page) choosePrint(d wikifs.Printed, whole func()) {
	view := p.view
	p.opts.Notify.Progress(pdfTopic, "Preparing the PDF…")
	view.PrintOutline(d, nil, func(o wikifs.PrintOutline, err error) {
		if p.view != view {
			p.opts.Notify.Clear(pdfTopic)
			return
		}
		if err != nil || !o.Partial || len(o.Entries) == 0 {
			whole()
			return
		}
		p.opts.Notify.Clear(pdfTopic)
		p.printed = d
		title := "Select pages to include"
		if d.Path != "" {
			title = "Select sections to include"
		}
		params := view.PrintArgs(d)
		params["title"] = title
		p.openServedWith("print_choice", params)
	})
}

// makePrint makes the PDF of what choosePrint was about, without the parts out.
func (p *Page) makePrint(out []string) {
	p.opts.Notify.Progress(pdfTopic, "Making the PDF…")
	p.view.PrintPDF(p.printed, out, func(name string, data []byte, err error) {
		if errors.Is(err, wikifs.ErrServerSwitched) {
			p.opts.Notify.Clear(pdfTopic)
			return
		}
		if err != nil {
			p.opts.Notify.Error(pdfTopic, "The PDF was not made: "+plain(err))
			return
		}
		p.keepPDF(name, data)
	})
}

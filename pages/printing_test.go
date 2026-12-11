package pages

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/print"
)

func TestPrintingHelpBuilds(t *testing.T) {
	p := NewPrintingHelp()
	if len(p.Children()) == 0 {
		t.Fatal("PrintingHelp has no content")
	}
}

func TestPrintingHelpBuildPrintIsCompact(t *testing.T) {
	p := NewPrintingHelp()
	alt, ok := print.ForPrint(p).(core.Widget)
	if !ok || alt == nil {
		t.Fatal("ForPrint did not resolve a print tree")
	}
	if alt == core.Widget(p) {
		t.Fatal("ForPrint returned the screen tree; want the BuildPrint composition")
	}
	screenCount := countWidgets(p)
	printCount := countWidgets(alt)
	if printCount == 0 {
		t.Fatal("print tree has no widgets")
	}
	if printCount >= screenCount {
		t.Errorf("print widgets = %d, screen widgets = %d; want fewer (preview section dropped)", printCount, screenCount)
	}
}

func countWidgets(root core.Widget) int {
	if root == nil {
		return 0
	}
	n := 1
	for _, c := range root.Children() {
		n += countWidgets(c)
	}
	return n
}

func TestPrintingHelpPaginates(t *testing.T) {
	p := NewPrintingHelp()
	spec := print.A4()
	pages := print.Paginate(
		print.BlocksOf(print.ForPrint(p)),
		nil, spec.ContentW(), spec.ContentH(),
	)
	if len(pages) == 0 {
		t.Fatal("PrintingHelp print tree yields no pages")
	}
	for _, pg := range pages {
		print.LayoutPage(pg, spec.Margin.Left, spec.Margin.Top)
	}
}

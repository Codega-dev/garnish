package sourcetrip

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
)

// TestAccordion_LayoutRoutesToBody is the round-trip regression for selecting a
// layout on an Accordion. The Accordion is a layout host: a layout/spacing prop
// must Construct onto its body container (not the accordion's own frame) and
// emit back as a SetLayout(layout.New…) call so the .glimmer.go round-trips.
func TestAccordion_LayoutRoutesToBody(t *testing.T) {
	props := map[string]interface{}{"Title": "Sec", "layout": "Horizontal", "spacing": 12}

	acc, ok := Construct("*inputs.Accordion", "acc", props).(*inputs.Accordion)
	if !ok {
		t.Fatal("Construct did not return an *Accordion")
	}
	lh, ok := acc.Body().(interface{ LayoutEngine() core.Layout })
	if !ok {
		t.Fatal("accordion body has no LayoutEngine accessor")
	}
	if _, ok := lh.LayoutEngine().(*layout.HorizontalLayout); !ok {
		t.Errorf("body layout = %T, want *HorizontalLayout (layout prop not routed to body)", lh.LayoutEngine())
	}

	lines, _, _ := emitSpecialProps("*inputs.Accordion", "acc", props)
	if joined := strings.Join(lines, "\n"); !strings.Contains(joined, "acc.SetLayout(layout.NewHorizontalLayout(theme.Active().Tokens.Space(3)))") {
		t.Errorf("emit missing the SetLayout line; got:\n%s", joined)
	}
}

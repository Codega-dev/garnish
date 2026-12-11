package sourcetrip

import (
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/print"
)

// TestPrintBreakProps_EmitRoundTrip exercises the Tier-1 persistence path
// for the pagination hints: props emit as plain bool assignments on the
// constructed variable, exactly like Resizable.
func TestPrintBreakProps_EmitRoundTrip(t *testing.T) {
	props := map[string]interface{}{"PrintBreakBefore": true, "PrintBreakAfter": true}
	lines, _, _ := Emit("*inputs.Container", "c", "c", props)

	for _, want := range []string{"c.PrintBreakBefore = true", "c.PrintBreakAfter = true"} {
		found := false
		for _, l := range lines {
			if strings.Contains(l, want) {
				found = true
			}
		}
		if !found {
			t.Errorf("Emit should include `%s`; got: %v", want, lines)
		}
	}
}

// TestPrintBreakProps_ApplyProps covers props reaching the live widget:
// ApplyProps writes the Tier-1 bools onto BaseWidget, which is what
// print.DefaultHint reads at pagination time.
func TestPrintBreakProps_ApplyProps(t *testing.T) {
	c := inputs.NewContainer("c")
	ApplyProps(c, map[string]interface{}{"PrintBreakBefore": true})
	if !c.Base().PrintBreakBefore {
		t.Error("PrintBreakBefore should be true after ApplyProps")
	}
	if h := print.DefaultHint(c); !h.BreakBefore || h.BreakAfter {
		t.Errorf("DefaultHint = %+v, want {BreakBefore:true BreakAfter:false KeepTogether:true}", h)
	}
}

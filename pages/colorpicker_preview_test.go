package pages

import (
	"path/filepath"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/glimmervariantsrc"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/sourcetrip"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestColorPickerGlimmerFile_PreviewBuildsRealWidgets: the colour picker's
// glimmer file names ColorPreview and SwatchPicker, which have no catalog
// entries. The parsed file keeps them as opaque children, and the preview
// builds the real widgets through glimmer's generated builder table (which
// page_builders_generated.go registers), not labelled placeholders.
func TestColorPickerGlimmerFile_PreviewBuildsRealWidgets(t *testing.T) {
	gr, err := glimmervariantsrc.GlimmerRoot()
	if err != nil {
		t.Skipf("glimmer not locatable (%v); skipping", err)
	}
	reg := catalog.New()
	doc, err := goread.Parse(filepath.Join(gr, "inputs", "color_picker_dialog.glimmer.go"), reg)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}

	calls := map[string]bool{}
	var walk func(n models.NodeJSON)
	walk = func(n models.NodeJSON) {
		if n.Type == sourcetrip.OpaqueType {
			if call, _ := n.Props[sourcetrip.OpaqueCallKey].(string); call != "" {
				calls[call] = true
			}
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	walk(doc.Root)
	for _, want := range []string{
		`NewColorPreview("colorpicker-preview")`,
		`NewSwatchPicker("colorpicker-swatches")`,
	} {
		if !calls[want] {
			t.Errorf("parsed file has no opaque child for %s (opaque calls: %v)", want, calls)
		}
	}

	w := Materialize(reg, doc)
	if w == nil {
		t.Fatal("Materialize returned nil")
	}
	if got := core.FindByID(w, "colorpicker-preview"); got == nil {
		t.Error("colorpicker-preview is missing from the preview")
	} else if _, ok := got.(*inputs.ColorPreview); !ok {
		t.Errorf("colorpicker-preview previews as %T, want *inputs.ColorPreview", got)
	}
	if got := core.FindByID(w, "colorpicker-swatches"); got == nil {
		t.Error("colorpicker-swatches is missing from the preview")
	} else if _, ok := got.(*inputs.SwatchPicker); !ok {
		t.Errorf("colorpicker-swatches previews as %T, want *inputs.SwatchPicker", got)
	}
}

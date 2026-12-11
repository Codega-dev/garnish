package pages

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
)

func TestExportGo_EmptyDocReturnsValidStub(t *testing.T) {
	doc := models.New()
	src, err := ExportGo(catalog.New(), doc, "main")
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if !strings.Contains(string(src), "package main") {
		t.Fatalf("expected package main in output, got:\n%s", src)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "exported.go", src, 0); err != nil {
		t.Fatalf("expected exported source to parse, got %v\n--- src ---\n%s", err, src)
	}
}

func TestExportGo_RoundTripsButton(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type:  "Button",
		ID:    "btn1",
		Props: map[string]interface{}{"text": "Click Me"},
	})
	src, err := ExportGo(reg, doc, "main")
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	got := string(src)
	if !strings.Contains(got, `inputs.NewButton("btn1", "Click Me")`) {
		t.Errorf("expected NewButton call in output, got:\n%s", got)
	}
	if !strings.Contains(got, "AddChild") {
		t.Errorf("expected AddChild wiring in output, got:\n%s", got)
	}
	// Validate the output is a parseable Go source file.
	if _, err := parser.ParseFile(token.NewFileSet(), "exported.go", src, 0); err != nil {
		t.Fatalf("export failed to parse: %v\n--- src ---\n%s", err, src)
	}
}

func TestExportGo_NestedTreesAddChild(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "c1"})
	doc.AddChild("c1", models.NodeJSON{Type: "Label", ID: "l1", Props: map[string]interface{}{"text": "inner"}})
	src, err := ExportGo(reg, doc, "main")
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	got := string(src)
	if !strings.Contains(got, "c1.AddChild(l1)") {
		t.Errorf("expected nested AddChild, got:\n%s", got)
	}
	if !strings.Contains(got, "root.AddChild(c1)") {
		t.Errorf("expected root.AddChild(c1), got:\n%s", got)
	}
}

func TestExportGo_RejectsUnknownType(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "TotallyUnregistered", ID: "x"})
	if _, err := ExportGo(reg, doc, "main"); err == nil {
		t.Fatalf("expected error for unknown widget type")
	}
}

func TestExportGo_StyleSubMapEmitsSetStyle(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "Label", ID: "l1",
		Props: map[string]interface{}{
			"text": "Hi",
			"style": map[string]interface{}{
				"background":   "token:Theme/SurfaceHighest",
				"borderRadius": 6,
				"padLeft":      4, "padTop": 5, "padRight": 6, "padBottom": 7,
			},
		},
	})
	src, err := ExportGo(reg, doc, "main")
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	got := string(src)
	if !strings.Contains(got, "SetStyle(&render.Style{") {
		t.Errorf("expected SetStyle call, got:\n%s", got)
	}
	// A style slot emits its token form, never a frozen literal: SetStyle
	// resolves the ref at Build time and re-resolves it on a theme change, so
	// the page follows the theme instead of pinning one colour into source.
	if !strings.Contains(got, `BackgroundColorToken: "token:Theme/SurfaceHighest"`) {
		t.Errorf("expected BackgroundColorToken, got:\n%s", got)
	}
	if strings.Contains(got, "color.RGBA") {
		t.Errorf("a style slot must not emit a colour literal, got:\n%s", got)
	}
	if !strings.Contains(got, "BorderRadius: 6") {
		t.Errorf("expected BorderRadius literal, got:\n%s", got)
	}
	if !strings.Contains(got, "Padding:") {
		t.Errorf("expected Padding field, got:\n%s", got)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "exported.go", src, 0); err != nil {
		t.Fatalf("export failed to parse: %v\n--- src ---\n%s", err, src)
	}
}

// A non-token colour in a style sub-map is legacy storage: the inspector no
// longer offers that editor (style is a theme.ColorValue field on the widget
// now), so the emitter drops it rather than freezing a literal back into the
// page — which is how pages/wiki.glimmer.go held a hardcoded white.
func TestExportGo_StyleSubMapDropsALegacyHexColour(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "Label", ID: "l1",
		Props: map[string]interface{}{
			"text":  "Hi",
			"style": map[string]interface{}{"background": "#112233", "borderRadius": 6},
		},
	})
	src, err := ExportGo(reg, doc, "main")
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	got := string(src)
	if strings.Contains(got, "color.RGBA") || strings.Contains(got, "112233") {
		t.Errorf("a legacy hex must not be emitted, got:\n%s", got)
	}
	if !strings.Contains(got, "BorderRadius: 6") {
		t.Errorf("the rest of the style still emits, got:\n%s", got)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "exported.go", src, 0); err != nil {
		t.Fatalf("export failed to parse: %v\n--- src ---\n%s", err, src)
	}
}

func TestExportGo_HintsSubMapEmitsHintsAssignments(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "Label", ID: "l1",
		Props: map[string]interface{}{
			"text": "Hi",
			"hints": map[string]interface{}{
				"fixedW":   200,
				"stretchH": 1,
			},
		},
	})
	src, err := ExportGo(reg, doc, "main")
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	got := string(src)
	// Fixed width with auto height → SetFixedSize(200, 0); stretch → SetStretch.
	if !strings.Contains(got, "SetFixedSize(200, 0)") {
		t.Errorf("expected SetFixedSize call, got:\n%s", got)
	}
	if !strings.Contains(got, "SetStretch(1, 0)") {
		t.Errorf("expected SetStretch call, got:\n%s", got)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "exported.go", src, 0); err != nil {
		t.Fatalf("export failed to parse: %v\n--- src ---\n%s", err, src)
	}
}

func TestExportGo_NoStyleOmitsColorImport(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "Label", ID: "l1",
		Props: map[string]interface{}{"text": "Hi"},
	})
	src, err := ExportGo(reg, doc, "main")
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	if strings.Contains(string(src), `"image/color"`) {
		t.Errorf("did not expect image/color import, got:\n%s", src)
	}
}

func TestExportGo_ContainerWithVerticalLayout(t *testing.T) {
	reg := catalog.New()
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type:  "Container",
		ID:    "box1",
		Props: map[string]interface{}{"layout": "Vertical", "spacing": 8},
	})
	src, err := ExportGo(reg, doc, "main")
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	got := string(src)
	if !strings.Contains(got, `inputs.NewContainer("box1")`) {
		t.Errorf("expected inputs.NewContainer call, got:\n%s", got)
	}
	// Spacing converges onto a theme scale rung rather than a bare pixel
	// literal (CLAUDE.md §5: geometry is a Space multiple), so 8 emits as
	// Space(2) — the saved file follows the theme instead of pinning a magic
	// number.
	if !strings.Contains(got, "layout.NewVerticalLayout(theme.Active().Tokens.Space(2))") {
		t.Errorf("expected layout.NewVerticalLayout call, got:\n%s", got)
	}
	if _, err := parser.ParseFile(token.NewFileSet(), "exported.go", src, 0); err != nil {
		t.Fatalf("export failed to parse: %v\n--- src ---\n%s", err, src)
	}
}

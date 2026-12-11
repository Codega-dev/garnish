package sourcetrip

import (
	"go/ast"
	"go/token"
	"image/color"
	"strconv"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/theme"
)

// TestConstruct_EditorAppliesStyle guards the user-reported regression: an
// inspector-set background on an Editor (a catalog-only widget, excluded from
// widgetschema) was stored in the node but never reached the live widget,
// because Construct's catalog fallback applied only BaseWidget bools — not the
// style. Editors paint their background from themedStyle, so the canvas (and a
// live reload) showed the theme default instead of the chosen colour. Emit
// already round-trips style; Construct now applies it too.
func TestConstruct_EditorAppliesStyle(t *testing.T) {
	w := Construct("*editors.Editor", "ed1", map[string]interface{}{
		StyleKey: map[string]interface{}{"background": "#ffffff"},
	})
	if w == nil {
		t.Fatal("Construct returned nil for *editors.Editor")
	}
	st := w.Base().Style()
	if st == nil || st.BackgroundColor == nil {
		t.Fatalf("Editor background not applied (style=%+v)", st)
	}
	if got := *st.BackgroundColor; got != (color.RGBA{R: 0xff, G: 0xff, B: 0xff, A: 0xff}) {
		t.Errorf("Editor background: got %+v, want white", got)
	}
}

// TestEmit_EditorRoundtripsViaCatalog guards the user-reported regression:
// dropping an Editor on the design canvas saved as
// `core.NewBaseWidget("Editor1")` because emitCtor only consulted
// widgetschema.Constructors and Editor lives in catalog only. The next
// load then read it back as a blank BaseWidget — "the page is just
// empty." Emit now falls back to the catalog so the file round-trips.
func TestEmit_EditorRoundtripsViaCatalog(t *testing.T) {
	lines, _, _ := Emit("*editors.Editor", "ed1", "ed1", nil)
	if len(lines) == 0 {
		t.Fatalf("Emit produced no lines for *editors.Editor (catalog fallback missed)")
	}
	got := lines[0]
	want := `ed1 := editors.NewEditor("ed1", nil)`
	if got != want {
		t.Errorf("Editor emit line:\n got %q\nwant %q", got, want)
	}
	if strings.Contains(got, "core.NewBaseWidget") {
		t.Errorf("Editor degraded to BaseWidget emit: %q", got)
	}
}

// TestEmit_EditorEditableProp guards the inspector "view only" toggle: the
// Editable bool is the one curated field the schema exposes for an Editor, so
// setting it view-only (Editable=false) must emit an assignment that reloads.
func TestEmit_EditorEditableProp(t *testing.T) {
	lines, _, _ := Emit("*editors.Editor", "ed1", "ed1", map[string]interface{}{
		"Editable": false,
	})
	joined := strings.Join(lines, "\n")
	want := `ed1.SetEditable(false)`
	if !strings.Contains(joined, want) {
		t.Errorf("Editable prop not emitted.\n got:\n%s\nwant a line %q", joined, want)
	}
}

// TestEmit_GoEditorRoundtripsViaCatalog covers the simpler one-arg
// catalog-only constructor. GoEditor takes only (id string), so no
// special-case args are needed beyond the catalog's Constructor +
// Qualifier metadata.
func TestEmit_GoEditorRoundtripsViaCatalog(t *testing.T) {
	lines, _, _ := Emit("*golang.GoEditor", "ge1", "ge1", nil)
	if len(lines) == 0 {
		t.Fatalf("Emit produced no lines for *golang.GoEditor")
	}
	want := `ge1 := golang.NewGoEditor("ge1")`
	if lines[0] != want {
		t.Errorf("GoEditor emit line:\n got %q\nwant %q", lines[0], want)
	}
}

// TestConstruct_EditorAppliesCuratedFields guards the user-reported regression
// behind "editing those values in the inspector didn't survive the write/read
// loop": Construct's catalog fallback applied only tier-1 BaseWidget bools, so
// every curated schema field — Editable and the row bounds — was emitted,
// parsed, and then dropped on the way back onto the live widget. The fallback
// now runs the same ApplyProps as any other widget.
func TestConstruct_EditorAppliesCuratedFields(t *testing.T) {
	w := Construct("*editors.Editor", "ed1", map[string]interface{}{
		"Editable": false,
		"MinRows":  6,
		"MaxRows":  20,
	})
	if w == nil {
		t.Fatal("Construct returned nil for *editors.Editor")
	}
	e, ok := w.(*editors.Editor)
	if !ok {
		t.Fatalf("Construct returned %T, want *editors.Editor", w)
	}
	defer e.Close()

	if e.Editable() {
		t.Error("Editable = true, want false (view-only toggle dropped)")
	}
	if e.MinRows != 6 {
		t.Errorf("MinRows = %d, want 6", e.MinRows)
	}
	if e.MaxRows != 20 {
		t.Errorf("MaxRows = %d, want 20", e.MaxRows)
	}
}

// TestEmit_EditorRowBoundsProps covers the emit half for the row bounds: both
// ints must reach the file, or the next load has nothing to read back.
func TestEmit_EditorRowBoundsProps(t *testing.T) {
	lines, _, _ := Emit("*editors.Editor", "ed1", "ed1", map[string]interface{}{
		"MinRows": 6,
		"MaxRows": 20,
	})
	joined := strings.Join(lines, "\n")
	for _, want := range []string{"ed1.MinRows = 6", "ed1.MaxRows = 20"} {
		if !strings.Contains(joined, want) {
			t.Errorf("row-bound prop not emitted.\n got:\n%s\nwant a line %q", joined, want)
		}
	}
}

// TestConstruct_EditorVariantAppliesStretch closes the loop on the chrome
// picker: the saved variant must reach the live widget through SetVariant (not
// a bare field write), because the variant also carries the row bounds and the
// stretch weight — a Page that came back with the Field's StretchV=0 would
// stop filling its pane.
func TestConstruct_EditorVariantAppliesStretch(t *testing.T) {
	w := Construct("*editors.Editor", "body", map[string]interface{}{
		"Variant": "EditorPage",
	})
	e, ok := w.(*editors.Editor)
	if !ok {
		t.Fatalf("Construct returned %T, want *editors.Editor", w)
	}
	defer e.Close()

	if e.Variant() != theme.EditorPage {
		t.Errorf("Variant = %v, want EditorPage", e.Variant())
	}
	if got := e.Base().Hints.StretchV; got != 1 {
		t.Errorf("StretchV = %d, want 1 (SetVariant carries the Page stretch default)", got)
	}
}

// TestConstruct_EditorVariantSelectsFlavor guards the flavor-backed
// variant interface: picking "Markdown Document" in the designer must
// reach the live widget as a Markdown flavor on Page chrome, through
// the catalog fallback's applyVariant pass (which the fallback
// previously skipped, leaving every dropped Editor a PlainText field).
func TestConstruct_EditorVariantSelectsFlavor(t *testing.T) {
	w := Construct("*editors.Editor", "doc", map[string]interface{}{
		"VariantName": "Markdown Document",
	})
	e, ok := w.(*editors.Editor)
	if !ok {
		t.Fatalf("Construct returned %T, want *editors.Editor", w)
	}
	defer e.Close()

	if e.FlavorKind() != editors.FlavorKindMarkdown {
		t.Errorf("FlavorKind = %d, want Markdown", int(e.FlavorKind()))
	}
	if e.Variant() != theme.EditorPage {
		t.Errorf("Variant = %v, want EditorPage", e.Variant())
	}
}

// TestConstruct_EditorSourceLoadsThroughVariant guards the content half:
// static Source must parse through the selected flavor, so a saved
// document reloads with its text intact.
func TestConstruct_EditorSourceLoadsThroughVariant(t *testing.T) {
	w := Construct("*editors.Editor", "doc", map[string]interface{}{
		"VariantName": "Markdown Document",
		"Source":      "# Title",
	})
	e, ok := w.(*editors.Editor)
	if !ok {
		t.Fatalf("Construct returned %T, want *editors.Editor", w)
	}
	defer e.Close()

	if got := e.Source(); got != "# Title" {
		t.Errorf("Source = %q, want %q", got, "# Title")
	}
}

// TestEmit_EditorVariantAndSource covers the emit half: the variant
// routes through catalog.ApplyVariant (so the built app gets the
// flavor and chrome) with the source loading after it.
func TestEmit_EditorVariantAndSource(t *testing.T) {
	lines, _, _ := Emit("*editors.Editor", "doc", "doc", map[string]interface{}{
		"VariantName": "Markdown Document",
		"Source":      "# Title",
	})
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, `catalog.ApplyVariant(doc, "Editor", "Markdown Document")`) {
		t.Errorf("variant not emitted via catalog.ApplyVariant:\n%s", joined)
	}
	if !strings.Contains(joined, `doc.SetSource("# Title")`) {
		t.Errorf("source not emitted via SetSource:\n%s", joined)
	}
	if ai, sa := strings.Index(joined, "ApplyVariant"), strings.Index(joined, "SetSource"); ai < 0 || sa < 0 || ai > sa {
		t.Errorf("ApplyVariant must precede SetSource:\n%s", joined)
	}
}

// TestParse_EditorSetSourceFoldsToProp guards the read half: a
// hand-authored ed.SetSource("...") call folds back into props["Source"]
// so the next save keeps it instead of stripping it as an unknown call.
func TestParse_EditorSetSourceFoldsToProp(t *testing.T) {
	props := map[string]interface{}{}
	call := SetterCall{
		Name: "SetSource",
		Args: []ast.Expr{&ast.BasicLit{Kind: token.STRING, Value: strconv.Quote("# Title")}},
	}
	if !parseSpecialMethod("*editors.Editor", call, props) {
		t.Fatal("parseSpecialMethod did not recognise Editor.SetSource")
	}
	if props["Source"] != "# Title" {
		t.Errorf("Source = %v, want %q", props["Source"], "# Title")
	}
}

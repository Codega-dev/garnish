package pagegen

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
)

// TestEmitPage_PageRuleBecomesAGap pins the gate that generated pages were
// missing: cmd/redesign-gate holds hand-authored pages to the page-structure
// rules, and until EmitPage ran them a generated page could ship a composition
// smell no check would ever see. The finding is a Gap, not an error — the page
// still parses and renders; what it needs is the model rung's judgement.
func TestEmitPage_PageRuleBecomesAGap(t *testing.T) {
	// Two peer panels in a row, neither of which declares a width: the
	// ragged-columns smell CheckRaggedWidth exists for.
	spec := PageSpec{Pages: []PageLayout{{
		Name: "Ragged",
		Root: Block{Primitive: "Page", Children: []Block{
			{Primitive: "Row", Children: []Block{
				{Primitive: "Section", Props: map[string]any{"title": "Left"}},
				{Primitive: "Section", Props: map[string]any{"title": "Right"}},
			}},
		}},
	}}}

	reg := catalog.New()
	page, gaps := NewResolver(reg, nil).ResolvePage(spec.Pages[0])
	if len(gaps) != 0 {
		t.Fatalf("resolve gaps: %v", gaps)
	}
	src, emitGaps, err := EmitPage(reg, page, "pages")
	if err != nil {
		t.Fatalf("EmitPage: %v\n%s", err, src)
	}

	var found *Gap
	for i, g := range emitGaps {
		if g.Kind == GapPageCheck {
			found = &emitGaps[i]
			break
		}
	}
	if found == nil {
		t.Fatalf("a page-rule violation must surface as a %s gap; gaps = %v\n%s", GapPageCheck, emitGaps, src)
	}
	if !strings.HasPrefix(found.Context, "ragged-width: ") {
		t.Errorf("the gap must name the rule it came from, got %q", found.Context)
	}
	if found.Where != "page Ragged" {
		t.Errorf("gap Where = %q, want the page it was found on", found.Where)
	}
}

// TestEmitPage_CleanPageHasNoPageCheckGaps is the other half: the rules must
// not fire on an ordinary page, or every generated page would arrive carrying
// noise a model rung then has to triage.
func TestEmitPage_CleanPageHasNoPageCheckGaps(t *testing.T) {
	_, gaps, err := Generate(groupsSpec(), Options{Package: "pages"})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	for _, g := range gaps {
		if g.Kind == GapPageCheck {
			t.Errorf("the golden page tripped a page rule: %s", g)
		}
	}
}

// TestEmitPage_AsymmetricEmitIsAnError injects the exact defect
// cmd/glimmer-roundtrip exists for: a document whose emitted form is not what
// re-reading and re-writing it produces. Props["Variant"] is the legacy typed
// enum spelling — gowrite writes `w.Variant = theme.ButtonFilled`, goread
// converges it onto the unified VariantName, and the second emit writes
// catalog.ApplyVariant instead. Nothing is lost here, but the same machinery
// silently DROPS a setter goread does not recognise, and only the byte compare
// can see either. It is an error, not a Gap: an emitter that does not agree
// with the reader is broken, not under-specified.
func TestEmitPage_AsymmetricEmitIsAnError(t *testing.T) {
	page := &Page{
		Name:     "Legacy",
		TypeName: "Legacy",
		FileName: "legacy.glimmer.go",
		Document: &models.Document{Version: 1, Root: models.NodeJSON{
			Type: "Container", ID: "legacy",
			Props: map[string]any{"layout": "Vertical"},
			Children: []models.NodeJSON{{
				Type: "Button", ID: "legacy-save",
				Props: map[string]any{"Text": "Save", "Variant": "ButtonFilled"},
			}},
		}},
	}

	src, gaps, err := EmitPage(catalog.New(), page, "pages")
	if err == nil {
		t.Fatalf("an emitter/reader disagreement must fail the emit; gaps = %v\n%s", gaps, src)
	}
	if !strings.Contains(err.Error(), "write→read→write") {
		t.Errorf("error should name the cycle that failed, got %v", err)
	}
	// The reported divergence has to point at the line that moved, or the
	// failure is unactionable on a 200-line page.
	if !strings.Contains(err.Error(), "Variant") {
		t.Errorf("error should quote the diverging line, got %v", err)
	}
	if src == nil {
		t.Error("the first emission should still come back, so a caller can show it")
	}
}

// goread ignores imports and gowrite imports only glimmer's packages for a
// fresh file, so the gate cannot see that a page constructing a garnish card
// would not compile. EmitPage adds the import itself — once, sorted, and not
// into the card's own package, which may not import itself.
func TestEmitPage_ImportsTheProjectPackagesItConstructsFrom(t *testing.T) {
	spec := PageSpec{Pages: []PageLayout{
		{Name: "host", FromDesign: true, Root: Block{Primitive: "Container", Props: map[string]any{"id": "host-root"}, Children: []Block{
			{Primitive: "Gadget", Props: map[string]any{"id": "gadget-card"}},
			{Primitive: "Gadget", Props: map[string]any{"id": "gadget-two"}},
		}}},
		{Name: "gadget", Card: true, FromDesign: true, Root: Block{Primitive: "Container", Props: map[string]any{"id": "gadget-root"}}},
	}}
	res, _, err := Generate(spec, Options{})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	host := string(res.Pages[0].Source)
	if n := strings.Count(host, `"example.com/garnish/cards"`); n != 1 {
		t.Errorf("cards imported %d times, want once:\n%s", n, host)
	}
	if strings.Contains(string(res.Pages[1].Source), "garnish/cards") {
		t.Errorf("the card imports its own package:\n%s", res.Pages[1].Source)
	}

	// The catalog's own widgets need nothing from garnish.
	reg := catalog.New()
	page, _ := NewResolver(reg, nil).ResolvePage(PageLayout{Name: "plain", Root: Block{Primitive: "Page", Children: []Block{{Primitive: "Button"}}}})
	src, _, err := EmitPage(reg, page, "pages")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(src), "example.com/garnish/") {
		t.Errorf("a plain page imports garnish:\n%s", src)
	}
}

package gowrite

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
)

// sampleDoc builds a doc whose root carries a vertical layout (emitted onto
// the receiver) and one Button child.
func sampleDoc() *models.Document {
	doc := models.New()
	doc.Root.Props = map[string]interface{}{"layout": "Vertical", "spacing": 8}
	doc.AddChild("root", models.NodeJSON{
		Type: "Button", ID: "btn1",
		Props: map[string]interface{}{"text": "Click", "checkable": true},
	})
	return doc
}

func TestEmitFile_ProducesCompilableGo(t *testing.T) {
	src, err := EmitFile(catalog.New(), sampleDoc(), "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	if !strings.Contains(got, "package main") {
		t.Errorf("missing package: %s", got)
	}
	if !strings.Contains(got, "func (page *Page) Build()") {
		t.Errorf("missing Build method: %s", got)
	}
	if !strings.Contains(got, `inputs.NewButton("btn1", "Click")`) {
		t.Errorf("missing widget call: %s", got)
	}
	if !strings.Contains(got, "page.AddChild(btn1)") {
		t.Errorf("missing AddChild on receiver: %s", got)
	}
	// A legacy int spacing prop converges onto the theme-following form on
	// emit (8px = Space(2) on the default grid).
	if !strings.Contains(got, "page.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))") {
		t.Errorf("missing root-node layout setter: %s", got)
	}
	if !strings.Contains(got, `"github.com/ricochet2200/glimmer/theme"`) {
		t.Errorf("Space() emission must import glimmer/theme: %s", got)
	}
}

// A filtering Tree renders its OWN chip FilterBar in a band above its header
// (inputs.Tree.ShowFilter), so the designer no longer emits a standalone
// FilterBar sibling — the old sibling flowed into the parent layout (landing
// beside the table in a horizontal row) and would now double-render.
func TestEmitBuildFunc_NoStandaloneFilterBar(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "Tree", ID: "tbl",
		Props: map[string]interface{}{"ShowFilter": true},
	})
	doc.Datasets = []models.Dataset{{Name: "tblData", Target: "tbl"}}

	src, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	if got := string(src); strings.Contains(got, "inputs.NewFilterBar(") {
		t.Errorf("no standalone FilterBar should be emitted (the Tree owns its own), got:\n%s", got)
	}
}

// TestEmitFile_DatasetVarNamespacedByPage guards the package-scope collision
// that broke the build when a second page also targeted a "Tree1": the
// generated `var Tree1Dataset` is package-level, so two pages emitting it in
// the same package fail with "Tree1Dataset redeclared". The var — and every
// reference to it in bindData — must carry the page type as a prefix.
func TestEmitFile_DatasetVarNamespacedByPage(t *testing.T) {
	makeDoc := func() *models.Document {
		doc := models.New()
		doc.AddChild("root", models.NodeJSON{
			Type: "Tree", ID: "Tree1",
			Props: map[string]interface{}{"Editable": true},
		})
		doc.Datasets = []models.Dataset{{Name: "tree1", Target: "Tree1"}}
		return doc
	}

	bugs, err := EmitFile(catalog.New(), makeDoc(), "pages", "Bugs")
	if err != nil {
		t.Fatalf("EmitFile(Bugs): %v", err)
	}
	got := string(bugs)
	if !strings.Contains(got, "var BugsTree1Dataset = models.Dataset{") {
		t.Errorf("expected page-prefixed dataset var decl, got:\n%s", got)
	}
	if !strings.Contains(got, "BugsTree1Dataset, gqlsource.FieldsFromColumns") {
		t.Errorf("bindData must reference the prefixed dataset var:\n%s", got)
	}
	// The bare, unprefixed name is the form that collided across pages.
	if strings.Contains(got, "var Tree1Dataset ") {
		t.Errorf("unprefixed dataset var must not be emitted:\n%s", got)
	}

	// A second page targeting a same-named widget gets a distinct var, so both
	// files compile in one package.
	settings, err := EmitFile(catalog.New(), makeDoc(), "pages", "Settings")
	if err != nil {
		t.Fatalf("EmitFile(Settings): %v", err)
	}
	if !strings.Contains(string(settings), "var SettingsTree1Dataset = models.Dataset{") {
		t.Errorf("second page must get its own prefixed dataset var:\n%s", string(settings))
	}
}

// Backward-compat: goread still skips a legacy standalone FilterBar left in an
// already-saved file, so opening + re-saving simply drops it (the Tree now
// renders its own bar). The bar never persists as a node, and re-emit contains
// no NewFilterBar.
func TestRoundTrip_LegacyFilterBarDropped(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "tbl"})
	doc.Datasets = []models.Dataset{{Name: "tblData", Target: "tbl"}}

	src1, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	// Simulate a legacy file that still carries the standalone bar sibling,
	// spliced into the (valid) emitted source just before the table's AddChild.
	legacy := strings.Replace(string(src1),
		"page.AddChild(tbl)",
		"tbl_filterbar := inputs.NewFilterBar(\"tbl-filterbar\", tbl)\n\tpage.AddChild(tbl_filterbar)\n\tpage.AddChild(tbl)",
		1)
	if !strings.Contains(legacy, "inputs.NewFilterBar(") {
		t.Fatalf("test setup: legacy bar not spliced into source:\n%s", legacy)
	}
	parsed, err := goread.ParseSource("page.glimmer.go", []byte(legacy), catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	// The legacy bar must NOT appear as a node in the parsed tree.
	for _, c := range parsed.Root.Children {
		if c.Type == "FilterBar" || strings.Contains(strings.ToLower(c.ID), "filterbar") {
			t.Errorf("legacy FilterBar leaked into the parsed node tree: %+v", c)
		}
	}
	if n := len(parsed.Root.Children); n != 1 {
		t.Fatalf("parsed root should have exactly the table child, got %d: %+v", n, parsed.Root.Children)
	}
	// Re-emit drops the legacy bar entirely — the Tree owns its own now.
	src2, err := EmitFile(catalog.New(), parsed, "main", "Page")
	if err != nil {
		t.Fatalf("re-EmitFile: %v", err)
	}
	if c := strings.Count(string(src2), "inputs.NewFilterBar("); c != 0 {
		t.Errorf("re-emit should drop the legacy FilterBar (0 expected), got %d:\n%s", c, src2)
	}
}

func TestEmitFile_DiagramAddsUMLImport(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "Diagram", ID: "dg1",
		Props: map[string]interface{}{"ShowGrid": true},
	})
	src, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	if !strings.Contains(got, `"github.com/ricochet2200/glimmer/uml"`) {
		t.Errorf("expected uml import, got:\n%s", got)
	}
	if !strings.Contains(got, `uml.NewDiagram("dg1")`) {
		t.Errorf("expected uml.NewDiagram call, got:\n%s", got)
	}
	if !strings.Contains(got, `dg1.ShowGrid = true`) {
		t.Errorf("expected ShowGrid assignment, got:\n%s", got)
	}
}

func TestEmitFile_NoDiagramOmitsUMLImport(t *testing.T) {
	src, err := EmitFile(catalog.New(), sampleDoc(), "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	if strings.Contains(string(src), `"github.com/ricochet2200/glimmer/uml"`) {
		t.Errorf("did not expect uml import for diagram-free doc, got:\n%s", string(src))
	}
}

// TestEmitFile_LegacyIconPropEmitsIconNameField covers the migration off the
// retired "icon" synthetic prop: a document authored when the inspector had a
// hand-built icon section emits the ordinary IconName field instead of a
// pre-resolved material.Get glyph, so the legacy key dies on the next save.
func TestEmitFile_LegacyIconPropEmitsIconNameField(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "Label", ID: "lbl1",
		Props: map[string]interface{}{"text": "Home", "icon": "home"},
	})
	src, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	if !strings.Contains(got, `lbl1.IconName = "home"`) {
		t.Errorf("expected IconName field assignment, got:\n%s", got)
	}
	if strings.Contains(got, `"example.com/garnish/pkg/icons/material"`) {
		t.Errorf("named icons resolve through the theme; no material import expected, got:\n%s", got)
	}
}

func TestRoundTrip_IconNameSurvivesEmitAndParse(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "Label", ID: "lbl1",
		Props: map[string]interface{}{"text": "Search", "IconName": "search"},
	})
	src, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	parsed, err := goread.ParseSource("page.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, src)
	}
	if len(parsed.Root.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(parsed.Root.Children))
	}
	got := parsed.Root.Children[0]
	if got.Type != "Label" {
		t.Errorf("expected Label, got %s", got.Type)
	}
	if got.Props["text"] != "Search" {
		t.Errorf("text round-trip: want %q, got %v", "Search", got.Props["text"])
	}
	if got.Props["IconName"] != "search" {
		t.Errorf("IconName round-trip: want %q, got %v", "search", got.Props["IconName"])
	}
}

// TestRoundTrip_StyleGradientElevationCorners covers the A1 Style round-trip:
// a Container whose style carries a background gradient, an elevation level,
// and per-corner border radii survives EmitFile → ParseSource intact. These
// are the extended Style fields that used to be silently dropped.
func TestRoundTrip_StyleGradientElevationCorners(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "Container", ID: "card",
		Props: map[string]interface{}{
			"style": map[string]interface{}{
				"gradStart":      "#fce6d0",
				"gradEnd":        "#df6951",
				"gradDir":        "vertical",
				"elevation":      2,
				"borderRadiusTL": 20,
				"borderRadiusTR": 20,
			},
		},
	})
	src, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	if !strings.Contains(string(src), "image/color") {
		t.Errorf("emitted source should import image/color for the gradient:\n%s", src)
	}
	parsed, err := goread.ParseSource("page.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, src)
	}
	if len(parsed.Root.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(parsed.Root.Children))
	}
	sm, _ := parsed.Root.Children[0].Props["style"].(map[string]interface{})
	if sm == nil {
		t.Fatalf("style sub-map missing after round-trip; props=%v", parsed.Root.Children[0].Props)
	}
	// The colors go in 6-digit and come back canonical (8-digit, alpha carried).
	// Colors are stored alpha-aware now; a 6-digit input means opaque.
	checks := map[string]interface{}{
		"gradStart":      "#fce6d0ff",
		"gradEnd":        "#df6951ff",
		"gradDir":        "vertical",
		"elevation":      2,
		"borderRadiusTL": 20,
		"borderRadiusTR": 20,
	}
	for k, want := range checks {
		if got := sm[k]; got != want {
			t.Errorf("style[%q]: want %v, got %v", k, want, got)
		}
	}
}

// TestRoundTrip_LabelTextAttr covers the A2 custom-text style round-trip: a
// Label whose TextAttr pins a proportional sans face at a custom size/weight
// survives EmitFile → ParseSource intact. This is the field that used to be
// silently dropped, flattening every styled heading back to the default font.
func TestRoundTrip_LabelTextAttr(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "Label", ID: "title",
		Props: map[string]interface{}{
			"text": "Dashboard",
			"textAttr": map[string]interface{}{
				"proportional": true,
				"family":       "Sans",
				"fontSize":     17,
				"weight":       700,
			},
		},
	})
	src, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	if !strings.Contains(string(src), "TextAttr = &render.TextAttr{") {
		t.Errorf("emitted source missing TextAttr assignment:\n%s", src)
	}
	parsed, err := goread.ParseSource("page.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, src)
	}
	got := parsed.Root.Children[0]
	tm, _ := got.Props["textAttr"].(map[string]interface{})
	if tm == nil {
		t.Fatalf("textAttr sub-map missing after round-trip; props=%v", got.Props)
	}
	checks := map[string]interface{}{
		"proportional": true,
		"family":       "Sans",
		"fontSize":     17,
		"weight":       700,
	}
	for k, want := range checks {
		if got := tm[k]; got != want {
			t.Errorf("textAttr[%q]: want %v, got %v", k, want, got)
		}
	}
}

// TestRoundTrip_ButtonNormalStyle covers the A3 per-state-style round-trip: a
// Button whose NormalStyle pins a custom brand background/text color and radius
// survives EmitFile → ParseSource intact. This is what lets a designer-authored
// brand button keep its look instead of snapping back to the theme variant.
func TestRoundTrip_ButtonNormalStyle(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "Button", ID: "cta",
		Props: map[string]interface{}{
			"text": "Get Pro Now!",
			"normalStyle": map[string]interface{}{
				"background":   "token:Theme/Primary",
				"textColor":    "token:Theme/OnPrimary",
				"borderRadius": 999,
			},
		},
	})
	src, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	if !strings.Contains(string(src), "NormalStyle = &render.Style{") {
		t.Errorf("emitted source missing NormalStyle assignment:\n%s", src)
	}
	parsed, err := goread.ParseSource("page.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, src)
	}
	got := parsed.Root.Children[0]
	ns, _ := got.Props["normalStyle"].(map[string]interface{})
	if ns == nil {
		t.Fatalf("normalStyle sub-map missing after round-trip; props=%v", got.Props)
	}
	// A style slot round-trips as a TOKEN reference. The writer no longer emits
	// a colour literal into a render.Style — per-instance colour lives on the
	// widget's own theme.ColorValue field — so the literals this fixture used to
	// carry would simply be dropped.
	if ns["background"] != "token:Theme/Primary" || ns["textColor"] != "token:Theme/OnPrimary" || ns["borderRadius"] != 999 {
		t.Errorf("normalStyle round-trip: got %v", ns)
	}
}

// TestRoundTrip_LinkTextAndUnderline covers the Link widget round-trip: its
// text (a promoted Label field) and Underline enum survive EmitFile →
// ParseSource.
func TestRoundTrip_LinkTextAndUnderline(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "Link", ID: "lnk",
		Props: map[string]interface{}{"text": "About", "Underline": "LinkUnderlineAlways"},
	})
	src, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	parsed, err := goread.ParseSource("page.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, src)
	}
	got := parsed.Root.Children[0]
	if got.Type != "Link" {
		t.Fatalf("type: got %s", got.Type)
	}
	if got.Props["text"] != "About" {
		t.Errorf("text round-trip: got %v", got.Props["text"])
	}
	if got.Props["Underline"] != "LinkUnderlineAlways" {
		t.Errorf("Underline round-trip: got %v", got.Props["Underline"])
	}
}

func TestEmitFile_LabelWithoutIconSkipsMaterialImport(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "Label", ID: "lbl1",
		Props: map[string]interface{}{"text": "Home"},
	})
	src, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	if strings.Contains(string(src), "material") {
		t.Errorf("did not expect material import for icon-less label, got:\n%s", src)
	}
}

func TestSave_FreshFileWritesTemplateAndScaffold(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "fresh.glimmer.go")
	if err := Save(path, sampleDoc(), catalog.New()); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if !strings.Contains(string(got), "func (fresh *Fresh) Build()") {
		t.Fatalf("expected Build method in output: %s", got)
	}
	// The sibling fresh.go should be scaffolded.
	sib, err := os.ReadFile(filepath.Join(dir, "fresh.go"))
	if err != nil {
		t.Fatalf("expected sibling fresh.go to be scaffolded: %v", err)
	}
	if !strings.Contains(string(sib), "type Fresh struct") {
		t.Errorf("scaffold missing struct: %s", sib)
	}
	if !strings.Contains(string(sib), "func NewFresh() *Fresh") {
		t.Errorf("scaffold missing constructor: %s", sib)
	}
	if !strings.Contains(string(sib), "fresh.Build()") {
		t.Errorf("scaffold constructor should call Build(): %s", sib)
	}
}

func TestSave_DoesNotClobberExistingSibling(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "keep.glimmer.go")
	sibPath := filepath.Join(dir, "keep.go")
	const sib = "package main\n\n// hand written\ntype Keep struct{ X int }\n"
	if err := os.WriteFile(sibPath, []byte(sib), 0o644); err != nil {
		t.Fatalf("seed sibling: %v", err)
	}
	if err := Save(path, sampleDoc(), catalog.New()); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, _ := os.ReadFile(sibPath)
	if string(got) != sib {
		t.Errorf("existing sibling was modified:\nwant:\n%s\ngot:\n%s", sib, got)
	}
}

// TestSave_PreservesContentOutsideBuild is the load-bearing test of the
// splice strategy: any code, comments, or imports the user added next to
// the Build method must survive a save cycle byte-for-byte (modulo gofmt).
func TestSave_PreservesContentOutsideBuild(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "manual.glimmer.go")
	original := `package main

import (
	"fmt"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/layout"
)

// Manual is the receiver type for this layout.
type Manual struct{ *core.BaseWidget }

// MyHelper is a comment-laden user helper that sits next to Build().
// The writer must not touch this when it rewrites Build.
func MyHelper(s string) string {
	return fmt.Sprintf("hello %s", s)
}

func (manual *Manual) Build() {
	manual.SetLayout(layout.NewVerticalLayout(0))
}

// trailing comment after build
var Marker = 42
`
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := Save(path, sampleDoc(), catalog.New()); err != nil {
		t.Fatalf("Save: %v", err)
	}
	out, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	got := string(out)
	if !strings.Contains(got, "MyHelper") {
		t.Errorf("MyHelper helper was lost:\n%s", got)
	}
	if !strings.Contains(got, "comment-laden user helper") {
		t.Errorf("user comment was lost:\n%s", got)
	}
	if !strings.Contains(got, `"fmt"`) {
		t.Errorf("user-added fmt import was lost:\n%s", got)
	}
	if !strings.Contains(got, "var Marker = 42") {
		t.Errorf("trailing var was lost:\n%s", got)
	}
	if !strings.Contains(got, "trailing comment after build") {
		t.Errorf("trailing comment was lost:\n%s", got)
	}
	if !strings.Contains(got, "type Manual struct") {
		t.Errorf("receiver struct was lost:\n%s", got)
	}
	if !strings.Contains(got, `inputs.NewButton("btn1", "Click")`) {
		t.Errorf("new Build body missing:\n%s", got)
	}
	if strings.Count(got, "func (manual *Manual) Build()") != 1 {
		t.Errorf("expected exactly one Build method, got %d:\n%s", strings.Count(got, "func (manual *Manual) Build()"), got)
	}
}

// TestRoundTrip_TabViewClosable verifies that a TabView with Closable=true
// survives an emit→parse round-trip.
func TestRoundTrip_TabViewClosable(t *testing.T) {
	doc := models.New()
	doc.Root.Props = map[string]interface{}{"layout": "Vertical"}
	doc.AddChild("root", models.NodeJSON{
		Type:  "TabView",
		ID:    "tv1",
		Props: map[string]interface{}{"Closable": true},
	})
	src, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	if !strings.Contains(got, "tv1.Closable = true") {
		t.Errorf("expected 'tv1.Closable = true' in emitted source:\n%s", got)
	}
	parsed, err := goread.ParseSource("page.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, src)
	}
	if len(parsed.Root.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(parsed.Root.Children))
	}
	child := parsed.Root.Children[0]
	if child.Type != "TabView" {
		t.Errorf("expected TabView child, got %s", child.Type)
	}
	if v, _ := child.Props["Closable"].(bool); !v {
		t.Errorf("Closable round-trip: want true, got %v (props=%v)", child.Props["Closable"], child.Props)
	}
}

// TestRoundTrip_TabIcons verifies that per-tab icons (the tabIcons
// parallel slice) emit as tv.SetTabIconByName(i, "name") lines after the
// AddTab lines, and parse back into Props["tabIcons"].
func TestRoundTrip_TabIcons(t *testing.T) {
	doc := models.New()
	doc.Root.Props = map[string]interface{}{"layout": "Vertical"}
	doc.AddChild("root", models.NodeJSON{
		Type: "TabView",
		ID:   "tv1",
		Props: map[string]interface{}{
			"tabLabels": []interface{}{"Home", "Settings"},
			// Only tab 1 has an icon; tab 0's slot stays "".
			"tabIcons": []interface{}{"", "settings"},
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "tab0", Props: map[string]interface{}{"layout": "Vertical"}},
			{Type: "Container", ID: "tab1", Props: map[string]interface{}{"layout": "Vertical"}},
		},
	})
	src, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	if !strings.Contains(got, `tv1.SetTabIconByName(1, "settings")`) {
		t.Errorf("expected SetTabIconByName(1, \"settings\") in emitted source:\n%s", got)
	}
	if strings.Contains(got, `tv1.SetTabIconByName(0,`) {
		t.Errorf("tab 0 has no icon — should not emit a SetTabIconByName(0, ...) line:\n%s", got)
	}
	parsed, err := goread.ParseSource("page.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, src)
	}
	tv := parsed.Root.Children[0]
	icons, _ := tv.Props["tabIcons"].([]interface{})
	if len(icons) != 2 || icons[0] != "" || icons[1] != "settings" {
		t.Errorf("tabIcons round-trip: got %v, want [\"\" \"settings\"]", tv.Props["tabIcons"])
	}
	labels, _ := tv.Props["tabLabels"].([]interface{})
	if len(labels) != 2 || labels[0] != "Home" || labels[1] != "Settings" {
		t.Errorf("tabLabels round-trip: got %v", tv.Props["tabLabels"])
	}
}

// TestRoundTrip_Stepper verifies that a Stepper's steps — each added with
// AddStep(label, child) where the label rides on the child node's stepLabel
// prop — plus its scalar props survive an emit → parse round-trip.
func TestRoundTrip_Stepper(t *testing.T) {
	doc := models.New()
	doc.Root.Props = map[string]interface{}{"layout": "Vertical"}
	doc.AddChild("root", models.NodeJSON{
		Type: "Stepper",
		ID:   "st1",
		Props: map[string]interface{}{
			"Orientation":      "StepperVertical",
			"AlternativeLabel": true,
			"NonLinear":        true,
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "s0", Props: map[string]interface{}{"layout": "Vertical", "stepLabel": "Account", "stepKey": "st-account"}},
			{Type: "Container", ID: "s1", Props: map[string]interface{}{"layout": "Vertical", "stepLabel": "Address"}},
		},
	})
	src, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	for _, want := range []string{
		`st1.AddStep("Account", `,
		`st1.AddStep("Address", `,
		`st1.SetStepKey(0, "st-account")`,
		`st1.SetAlternativeLabel(true)`,
		`st1.SetNonLinear(true)`,
		`inputs.StepperVertical`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("emitted source missing %q:\n%s", want, got)
		}
	}
	parsed, err := goread.ParseSource("page.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, src)
	}
	st := parsed.Root.Children[0]
	if st.Type != "Stepper" {
		t.Fatalf("expected Stepper child, got %s", st.Type)
	}
	if len(st.Children) != 2 {
		t.Fatalf("expected 2 steps, got %d", len(st.Children))
	}
	if lbl, _ := st.Children[0].Props["stepLabel"].(string); lbl != "Account" {
		t.Errorf("step 0 label: got %q, want Account (props=%v)", lbl, st.Children[0].Props)
	}
	if lbl, _ := st.Children[1].Props["stepLabel"].(string); lbl != "Address" {
		t.Errorf("step 1 label: got %q, want Address", lbl)
	}
	if key, _ := st.Children[0].Props["stepKey"].(string); key != "st-account" {
		t.Errorf("step 0 key: got %q, want st-account (props=%v)", key, st.Children[0].Props)
	}
	if _, has := st.Children[1].Props["stepKey"]; has {
		t.Errorf("step 1 should carry no stepKey prop, got %v", st.Children[1].Props["stepKey"])
	}
	if v, _ := st.Props["AlternativeLabel"].(bool); !v {
		t.Errorf("AlternativeLabel round-trip: got %v", st.Props["AlternativeLabel"])
	}
	if v, _ := st.Props["NonLinear"].(bool); !v {
		t.Errorf("NonLinear round-trip: got %v", st.Props["NonLinear"])
	}
	if st.Props["Orientation"] != "StepperVertical" {
		t.Errorf("Orientation round-trip: got %v", st.Props["Orientation"])
	}
}

// TestSave_TabViewClosable_DiskRoundTrip uses Save (writes to disk) and
// goread.Parse (reads from disk) to cover the exact Ctrl+S → reopen path.
func TestSave_TabViewClosable_DiskRoundTrip(t *testing.T) {
	doc := models.New()
	doc.Root.Props = map[string]interface{}{"layout": "Vertical"}
	doc.AddChild("root", models.NodeJSON{
		Type:  "TabView",
		ID:    "tv1",
		Props: map[string]interface{}{"Closable": true},
	})
	dir := t.TempDir()
	path := filepath.Join(dir, "page.glimmer.go")
	if err := Save(path, doc, catalog.New()); err != nil {
		t.Fatalf("Save: %v", err)
	}
	contents, _ := os.ReadFile(path)
	if !strings.Contains(string(contents), "tv1.Closable = true") {
		t.Errorf("saved file missing 'tv1.Closable = true':\n%s", contents)
	}
	parsed, err := goread.Parse(path, catalog.New())
	if err != nil {
		t.Fatalf("Parse after Save: %v\n--- file ---\n%s", err, contents)
	}
	if len(parsed.Root.Children) != 1 {
		t.Fatalf("expected 1 child after reload, got %d", len(parsed.Root.Children))
	}
	if v, _ := parsed.Root.Children[0].Props["Closable"].(bool); !v {
		t.Errorf("Closable lost after Save+Parse (props=%v)", parsed.Root.Children[0].Props)
	}
}

// TestSave_AddsMissingColorImportOnSplice ensures that when the existing
// file doesn't import image/color but the new Build needs it, the writer
// inserts the import without disturbing the others.
func TestSave_AddsMissingColorImportOnSplice(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "needs_color.glimmer.go")
	original := `package main

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/layout"
)

type NeedsColor struct{ *core.BaseWidget }

func (needsColor *NeedsColor) Build() {
	needsColor.SetLayout(layout.NewVerticalLayout(0))
}
`
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	// A theme.ColorValue pinned to a fixed colour is what needs image/color now;
	// a style slot only ever emits its token form, so it never pulls the import.
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "box1",
		Props: map[string]interface{}{"Fill": "#abcdefff"}})
	if err := Save(path, doc, catalog.New()); err != nil {
		t.Fatalf("Save: %v", err)
	}
	out, _ := os.ReadFile(path)
	got := string(out)
	if !strings.Contains(got, `"image/color"`) {
		t.Errorf("expected image/color import to be added, got:\n%s", got)
	}
	if !strings.Contains(got, "color.RGBA") {
		t.Errorf("expected color.RGBA reference, got:\n%s", got)
	}
}

// TestSave_TokenBoundBackgroundRoundTrips verifies a token-bound style colour
// emits the *Token string field (not a color.RGBA literal) and parses back to
// the same "token:…" ref in the style sub-map.
func TestSave_TokenBoundBackgroundRoundTrips(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "bound.glimmer.go")
	original := `package main

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/layout"
)

type Bound struct{ *core.BaseWidget }

func (bound *Bound) Build() {
	bound.SetLayout(layout.NewVerticalLayout(0))
}
`
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	const ref = "token:Theme/Primary"
	doc := models.New()
	doc.Root.Props = map[string]interface{}{
		"style": map[string]interface{}{"background": ref},
	}
	if err := Save(path, doc, catalog.New()); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, _ := os.ReadFile(path)
	src := string(got)
	if !strings.Contains(src, `BackgroundColorToken: "`+ref+`"`) {
		t.Errorf("expected BackgroundColorToken emit, got:\n%s", src)
	}
	if strings.Contains(src, "color.RGBA") {
		t.Errorf("a bound background must not emit a color.RGBA literal, got:\n%s", src)
	}

	parsed, err := goread.Parse(path, catalog.New())
	if err != nil {
		t.Fatalf("goread.Parse: %v", err)
	}
	sm, _ := parsed.Root.Props["style"].(map[string]interface{})
	if sm["background"] != ref {
		t.Errorf("round-trip background = %v, want %q", sm["background"], ref)
	}
}

// TestSave_TokenBoundWidgetColorRoundTrips verifies a token-bound widget color
// property (Separator.Color, a *color.RGBA field) emits theme.ColorRefPtr(...)
// with the theme import and parses back to the same ref. Also covers the goread
// fix where &color.RGBA{R: 0x..} literals previously decoded to #000000.
func TestSave_TokenBoundWidgetColorRoundTrips(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	dir := t.TempDir()
	path := filepath.Join(dir, "wc.glimmer.go")
	original := `package main

import "github.com/ricochet2200/glimmer/core"

type WC struct{ *core.BaseWidget }

func (wc *WC) Build() {}
`
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	const ref = "token:Theme/Primary"
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Separator", ID: "sep1",
		Props: map[string]interface{}{"Color": ref}})
	if err := Save(path, doc, reg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	src, _ := os.ReadFile(path)
	if !strings.Contains(string(src), `theme.ColorValue{Token: "Primary"}`) {
		t.Errorf("expected a token-bound ColorValue emit, got:\n%s", src)
	}
	if strings.Contains(string(src), "color.RGBA{R:") {
		t.Errorf("the token was resolved to a literal at save time, which freezes it:\n%s", src)
	}
	if !strings.Contains(string(src), `"github.com/ricochet2200/glimmer/theme"`) {
		t.Errorf("expected glimmer/theme import, got:\n%s", src)
	}

	parsed, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("goread.Parse: %v", err)
	}
	if len(parsed.Root.Children) != 1 || parsed.Root.Children[0].Props["Color"] != ref {
		t.Errorf("round-trip Color = %v, want %q", parsed.Root.Children[0].Props["Color"], ref)
	}
}

// TestSave_WidgetColorLiteralRoundTrips guards the intLit hex-parse fix: a
// literal widget color must survive Save→Parse instead of decoding to #000000.
func TestSave_WidgetColorLiteralRoundTrips(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	dir := t.TempDir()
	path := filepath.Join(dir, "wcl.glimmer.go")
	os.WriteFile(path, []byte("package main\n\nimport \"github.com/ricochet2200/glimmer/core\"\n\ntype WCL struct{ *core.BaseWidget }\n\nfunc (wcl *WCL) Build() {}\n"), 0o644)
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Separator", ID: "sep1",
		Props: map[string]interface{}{"Color": "#abcdef"}})
	if err := Save(path, doc, reg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	parsed, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("goread.Parse: %v", err)
	}
	if got := parsed.Root.Children[0].Props["Color"]; got != "#abcdefff" {
		t.Errorf("round-trip Color = %v, want #abcdefff (6-digit input normalises to canonical)", got)
	}
}

// TestSave_TranslucentColorSurvivesRoundTrip is the regression test for the
// alpha bug: a non-opaque color used to survive the write (emission always wrote
// a real A channel) and then die on the read, because the props form was
// "#RRGGBB" and the parser required exactly 7 characters. Both halves now go
// through the canonical codec, so transparency makes the full trip.
func TestSave_TranslucentColorSurvivesRoundTrip(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	dir := t.TempDir()
	path := filepath.Join(dir, "alpha.glimmer.go")
	os.WriteFile(path, []byte("package main\n\nimport \"github.com/ricochet2200/glimmer/core\"\n\ntype Alpha struct{ *core.BaseWidget }\n\nfunc (alpha *Alpha) Build() {}\n"), 0o644)

	const translucent = "#11223380" // A = 0x80
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Separator", ID: "sep1",
		Props: map[string]interface{}{"Color": translucent}})
	if err := Save(path, doc, reg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	parsed, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("goread.Parse: %v", err)
	}
	if got := parsed.Root.Children[0].Props["Color"]; got != translucent {
		t.Errorf("round-trip Color = %v, want %s — alpha was lost", got, translucent)
	}
}

// A translucent colour on a widget's own style FIELD must survive. This used to
// be asserted through a style sub-map; the writer no longer emits a literal
// there, and a per-instance colour persists as a theme.ColorValue instead —
// which is the path that has to keep its alpha.
func TestSave_TranslucentStyleColorSurvivesRoundTrip(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	dir := t.TempDir()
	path := filepath.Join(dir, "alphastyle.glimmer.go")
	os.WriteFile(path, []byte("package main\n\nimport \"github.com/ricochet2200/glimmer/core\"\n\ntype AlphaStyle struct{ *core.BaseWidget }\n\nfunc (alphastyle *AlphaStyle) Build() {}\n"), 0o644)

	const translucent = "#5b3fe040" // A = 0x40
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "box1",
		Props: map[string]interface{}{"Fill": translucent}})
	if err := Save(path, doc, reg); err != nil {
		t.Fatalf("Save: %v", err)
	}
	parsed, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("goread.Parse: %v", err)
	}
	if got := parsed.Root.Children[0].Props["Fill"]; got != translucent {
		t.Errorf("round-trip Fill = %v, want %s — alpha was lost", got, translucent)
	}
}

// TestSave_NoBuildMethodAppends covers the case where the user has a
// .glimmer.go file with the receiver struct but no Build method yet. Save
// should append a Build method rather than overwriting their work.
func TestSave_NoBuildMethodAppends(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "no_build.glimmer.go")
	original := `package main

import (
	"fmt"

	"github.com/ricochet2200/glimmer/core"
)

type NoBuild struct{ *core.BaseWidget }

func helper() { fmt.Println("hi") }
`
	if err := os.WriteFile(path, []byte(original), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	if err := Save(path, sampleDoc(), catalog.New()); err != nil {
		t.Fatalf("Save: %v", err)
	}
	out, _ := os.ReadFile(path)
	got := string(out)
	if !strings.Contains(got, "func helper()") {
		t.Errorf("user helper was lost:\n%s", got)
	}
	if !strings.Contains(got, "func (noBuild *NoBuild) Build()") {
		t.Errorf("Build method was not appended:\n%s", got)
	}
}

// TestRoundTrip_WireWithConstArg covers the navigation pattern: a Button's
// payload-less Clicked signal wired to StackedWidget.Select(int) with a
// constant page index. The subscribe statement lives inside Build() so it
// can reference the construction locals directly; no separate Wire()
// function is emitted.
func TestRoundTrip_WireWithConstArg(t *testing.T) {
	doc := models.New()
	doc.Root.Props = map[string]interface{}{"layout": "Vertical"}
	doc.AddChild("root", models.NodeJSON{Type: "Button", ID: "btn1", Props: map[string]interface{}{"text": "Go"}})
	doc.AddChild("root", models.NodeJSON{
		Type: "StackedWidget", ID: "sw1",
		Children: []models.NodeJSON{
			{Type: "Label", ID: "p0", Props: map[string]interface{}{"text": "0"}},
			{Type: "Label", ID: "p1", Props: map[string]interface{}{"text": "1"}},
			{Type: "Label", ID: "p2", Props: map[string]interface{}{"text": "2"}},
		},
	})
	doc.Wires = []models.Wire{{
		SenderID: "btn1", SenderType: "Button", SignalName: "Clicked",
		ReceiverID: "sw1", ReceiverType: "StackedWidget", Method: "Select",
		Args: []models.Arg{{Value: 2}},
	}}

	src, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	if !strings.Contains(got, "btn1.SubscribeClicked(func() { sw1.Select(2) })") {
		t.Errorf("emitted subscribe wrong:\n%s", got)
	}
	if strings.Contains(got, "func Wire(") {
		t.Errorf("did not expect a top-level Wire() function:\n%s", got)
	}
	if !strings.Contains(got, "// Wires") {
		t.Errorf("missing `// Wires` anchor comment inside Build:\n%s", got)
	}
	// The subscribe must sit before Build's closing brace, not at file
	// scope. A coarse positional check is enough — Build() is the only
	// declaration in the emitted file aside from the package clause.
	if i, j := strings.Index(got, "func (page *Page) Build()"), strings.Index(got, "btn1.SubscribeClicked"); i < 0 || j < i {
		t.Errorf("subscribe not inside Build() body:\n%s", got)
	}

	parsed, err := goread.ParseSource("page.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, src)
	}
	if len(parsed.Wires) != 1 {
		t.Fatalf("expected 1 wire, got %d (%+v)", len(parsed.Wires), parsed.Wires)
	}
	w := parsed.Wires[0]
	if w.SenderID != "btn1" || w.SignalName != "Clicked" || w.ReceiverID != "sw1" || w.Method != "Select" {
		t.Errorf("wire identity wrong: %+v", w)
	}
	if w.PassSignalParam {
		t.Errorf("PassSignalParam should be false for a no-payload signal")
	}
	if len(w.Args) != 1 {
		t.Fatalf("expected 1 arg, got %d (%+v)", len(w.Args), w.Args)
	}
	if n, _ := w.Args[0].Value.(int); n != 2 {
		t.Errorf("arg round-trip: want int 2, got %v (%T)", w.Args[0].Value, w.Args[0].Value)
	}
}

// TestRoundTrip_RowClickedToPlainWidgetRecordScope covers the Actions-step
// master-detail wire to a widget whose type declares no setter: a Tree's
// RowClicked keyed into a Container's record scope. The emitter routes
// through databinding (a direct call would not compile); parsing it back
// yields the same widget-method wire, so the save is stable.
func TestRoundTrip_RowClickedToPlainWidgetRecordScope(t *testing.T) {
	doc := models.New()
	doc.Root.Props = map[string]interface{}{"layout": "Vertical"}
	doc.AddChild("root", models.NodeJSON{Type: "Tree", ID: "tree1"})
	doc.AddChild("root", models.NodeJSON{Type: "Container", ID: "card1"})
	doc.Wires = []models.Wire{{
		SenderID: "tree1", SenderType: "Tree", SignalName: "RowClicked",
		ReceiverID: "card1", ReceiverType: "Container", Method: "SetRecordID",
		Args: []models.Arg{{Type: "string", FromSignal: true, FromSignalField: "Key"}},
	}}

	src, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	want := "tree1.SubscribeRowClicked(func(v inputs.RowActivated) { databinding.SetRecordID(card1, string(v.Key)) })"
	if !strings.Contains(got, want) {
		t.Errorf("emitted subscribe wrong:\n%s\nwant it to contain:\n%s", got, want)
	}
	if !strings.Contains(got, `"example.com/garnish/app/databinding"`) {
		t.Errorf("saved page calls databinding without importing it:\n%s", got)
	}

	parsed, err := goread.ParseSource("page.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, src)
	}
	if len(parsed.Wires) != 1 {
		t.Fatalf("expected 1 wire, got %d (%+v)", len(parsed.Wires), parsed.Wires)
	}
	w := parsed.Wires[0]
	if w.SenderID != "tree1" || w.SignalName != "RowClicked" || w.ReceiverID != "card1" || w.Method != "SetRecordID" {
		t.Errorf("wire identity wrong: %+v", w)
	}
	if len(w.Args) != 1 || !w.Args[0].FromSignal || w.Args[0].FromSignalField != "Key" {
		t.Errorf("args = %+v, want the Key projection back", w.Args)
	}

	// Re-emitting the parsed wire must reproduce the same subscribe line:
	// the databinding form is stable, not a one-way degradation.
	src2, err := EmitFile(catalog.New(), parsed, "main", "Page")
	if err != nil {
		t.Fatalf("re-emit: %v", err)
	}
	if !strings.Contains(string(src2), want) {
		t.Errorf("re-emit lost the databinding form:\n%s", src2)
	}
}

// TestNeedsDatabindingRecordEmit_OnlyWithoutDeclaredSetter pins the
// fallback's boundary: a receiver type declaring SetRecordID keeps the
// direct call, a known type without it routes through databinding, and an
// unknown type is left alone (today's behavior for hand-built wires).
func TestNeedsDatabindingRecordEmit_OnlyWithoutDeclaredSetter(t *testing.T) {
	reg := catalog.New()
	reg.Register(&catalog.Entry{Type: "Bug", Methods: []catalog.MethodEntry{
		{Name: "SetRecordID", ParamTypes: []string{"string"}},
	}})
	reg.Register(&catalog.Entry{Type: "Bare"})
	wire := func(typ string) models.Wire {
		return models.Wire{
			SenderID: "tree1", SenderType: "Tree", SignalName: "RowClicked",
			ReceiverID: "card1", ReceiverType: typ, Method: "SetRecordID",
			Args: []models.Arg{{Type: "string", FromSignal: true, FromSignalField: "Key"}},
		}
	}
	if needsDatabindingRecordEmit(reg, wire("Bug")) {
		t.Error("a type declaring SetRecordID must keep the direct call")
	}
	if !needsDatabindingRecordEmit(reg, wire("Bare")) {
		t.Error("a known type without the setter must route through databinding")
	}
	if needsDatabindingRecordEmit(reg, wire("Unknown")) {
		t.Error("an unknown type must keep today's direct call")
	}
}

// TestRoundTrip_WirePayloadedSignalToNullarySlot covers the master-detail-in-a-
// dialog control-flow wire: a Tree's Activated(RowActivated) signal fires a
// Dialog's nullary Open() slot, discarding the payload (the row identity reaches
// the detail via a data binding on activatedRow, not through Open). The emitted
// closure names the unused payload `_`.
func TestRoundTrip_WirePayloadedSignalToNullarySlot(t *testing.T) {
	doc := models.New()
	doc.Root.Props = map[string]interface{}{"layout": "Vertical"}
	doc.AddChild("root", models.NodeJSON{Type: "Table", ID: "tree1"})
	doc.AddChild("root", models.NodeJSON{Type: "Dialog", ID: "dlg1"})
	doc.Wires = []models.Wire{{
		SenderID: "tree1", SenderType: "Tree", SignalName: "Activated",
		SignalParamType: "RowActivated",
		ReceiverID:      "dlg1", ReceiverType: "Dialog", Method: "Open",
	}}

	src, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	if !strings.Contains(got, "tree1.SubscribeActivated(func(_ inputs.RowActivated) { dlg1.Open() })") {
		t.Errorf("emitted activation→open subscribe wrong:\n%s", got)
	}

	parsed, err := goread.ParseSource("page.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, src)
	}
	if len(parsed.Wires) != 1 {
		t.Fatalf("expected 1 wire, got %d (%+v)", len(parsed.Wires), parsed.Wires)
	}
	w := parsed.Wires[0]
	if w.SignalName != "Activated" || w.Method != "Open" || w.ReceiverID != "dlg1" {
		t.Errorf("wire identity wrong: %+v", w)
	}
	if w.PassSignalParam {
		t.Errorf("PassSignalParam should be false — the nullary slot ignores the payload")
	}
}

// TestRoundTrip_WireToReceiver covers the page-handler shape: a switch
// group's Changed(int) signal wired to a method on the page receiver. The
// SignalConnector can't produce this yet (discovery is deferred), but the
// emit/parse path must accept it so a future picker can.
func TestRoundTrip_WireToReceiver(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "ButtonGroup", ID: "sw1"})
	// The receiver var derived from typeName "Page" is "page" — that's the
	// root's ID for round-trip.
	doc.Wires = []models.Wire{{
		SenderID: "sw1", SenderType: "ButtonGroup", SignalName: "Changed",
		SignalParamType: "int", PassSignalParam: true,
		ReceiverID: "page", ReceiverType: "Page", Method: "HandleDarkMode",
	}}

	src, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	if !strings.Contains(got, "sw1.SubscribeChanged(func(v int) { page.HandleDarkMode(v) })") {
		t.Errorf("emitted subscribe wrong:\n%s", got)
	}

	parsed, err := goread.ParseSource("page.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, src)
	}
	if len(parsed.Wires) != 1 {
		t.Fatalf("expected 1 wire, got %d (%+v)", len(parsed.Wires), parsed.Wires)
	}
	w := parsed.Wires[0]
	if w.SenderID != "sw1" || w.SignalName != "Changed" || w.ReceiverID != "page" || w.Method != "HandleDarkMode" {
		t.Errorf("wire identity wrong: %+v", w)
	}
	if !w.PassSignalParam {
		t.Errorf("PassSignalParam should be true when closure forwards the payload")
	}
	if w.SignalParamType != "int" {
		t.Errorf("SignalParamType: want int, got %q", w.SignalParamType)
	}
	if w.ReceiverType != "Page" {
		t.Errorf("ReceiverType: want Page (root), got %q", w.ReceiverType)
	}
}

// TestRoundTrip_WireWithMultiPayloadSignal covers the new 2-payload
// signal scenario: DataGrid.CellEdited(row int, col int) → page
// HandleCellEdit(int, int, string). The two payloads thread into the
// two int slots via FromSignalIdx=0 / FromSignalIdx=1; the string
// slot stays a constant. The closure signature uses indexed names
// (v0, v1) so the slot bindings stay addressable.
func TestRoundTrip_WireWithMultiPayloadSignal(t *testing.T) {
	doc := models.New()
	// Use a real glimmer widget so sourcetrip can emit a constructor for
	// it; the multi-payload signal info lives on the Wire itself, so the
	// emit/parse paths don't need to consult the catalog for it.
	doc.AddChild("root", models.NodeJSON{Type: "ButtonGroup", ID: "grid1"})
	reg := catalog.New()
	doc.Wires = []models.Wire{{
		SenderID: "grid1", SenderType: "ButtonGroup", SignalName: "CellEdited",
		SignalParamTypes: []string{"int", "int"},
		ReceiverID:       "page", ReceiverType: "Page", Method: "HandleCellEdit",
		Args: []models.Arg{
			{Type: "int", FromSignal: true, FromSignalIdx: 0},
			{Type: "int", FromSignal: true, FromSignalIdx: 1},
			{Value: "edited"},
		},
	}}

	src, err := EmitFile(reg, doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	want := `grid1.SubscribeCellEdited(func(v0 int, v1 int) { page.HandleCellEdit(v0, v1, "edited") })`
	if !strings.Contains(got, want) {
		t.Errorf("emitted subscribe missing multi-payload closure:\nwant: %s\n--- got ---\n%s", want, got)
	}

	parsed, err := goread.ParseSource("page.glimmer.go", src, reg)
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, src)
	}
	if len(parsed.Wires) != 1 {
		t.Fatalf("expected 1 wire, got %d", len(parsed.Wires))
	}
	w := parsed.Wires[0]
	if len(w.SignalParamTypes) != 2 || w.SignalParamTypes[0] != "int" || w.SignalParamTypes[1] != "int" {
		t.Errorf("SignalParamTypes round-trip: want [int int], got %v", w.SignalParamTypes)
	}
	if len(w.Args) != 3 {
		t.Fatalf("expected 3 args, got %d", len(w.Args))
	}
	if !w.Args[0].FromSignal || w.Args[0].FromSignalIdx != 0 {
		t.Errorf("args[0] should be FromSignal v0, got %+v", w.Args[0])
	}
	if !w.Args[1].FromSignal || w.Args[1].FromSignalIdx != 1 {
		t.Errorf("args[1] should be FromSignal v1, got %+v", w.Args[1])
	}
	if w.Args[2].FromSignal {
		t.Errorf("args[2] should be constant, got FromSignal")
	}
	if s, _ := w.Args[2].Value.(string); s != "edited" {
		t.Errorf("args[2] constant: want \"edited\", got %v", w.Args[2].Value)
	}
}

// A signal the catalog does not list keeps the type of what it brings, which only the
// source says; without it the closure of the next save would not compile.
func TestRoundTrip_WireOfASignalOutsideTheCatalog(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "ButtonGroup", ID: "grid1"})
	reg := catalog.New()
	doc.Wires = []models.Wire{{
		SenderID: "grid1", SenderType: "ButtonGroup", SignalName: "Picked",
		SignalParamTypes: []string{"other.Pick"},
		ReceiverID:       "page", ReceiverType: "Page", Method: "Take",
		Args: []models.Arg{{FromSignal: true}},
	}}
	want := `grid1.SubscribePicked(func(v other.Pick) { page.Take(v) })`
	for range 2 {
		src, err := EmitFile(reg, doc, "main", "Page")
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(src), want) {
			t.Fatalf("no %s in\n%s", want, src)
		}
		if doc, err = goread.ParseSource("page.glimmer.go", src, reg); err != nil {
			t.Fatal(err)
		}
	}
}

// TestRoundTrip_WireWithMultiPayloadSignalSwapped checks that swapping
// which slot reads which payload index round-trips correctly: arg 0
// reads v1 (col), arg 1 reads v0 (row). The closure call should be
// `HandleCellEdit(v1, v0, "edited")`.
func TestRoundTrip_WireWithMultiPayloadSignalSwapped(t *testing.T) {
	doc := models.New()
	// Use a real glimmer widget so sourcetrip can emit a constructor for
	// it; the multi-payload signal info lives on the Wire itself, so the
	// emit/parse paths don't need to consult the catalog for it.
	doc.AddChild("root", models.NodeJSON{Type: "ButtonGroup", ID: "grid1"})
	reg := catalog.New()
	doc.Wires = []models.Wire{{
		SenderID: "grid1", SenderType: "ButtonGroup", SignalName: "CellEdited",
		SignalParamTypes: []string{"int", "int"},
		ReceiverID:       "page", ReceiverType: "Page", Method: "HandleCellEdit",
		Args: []models.Arg{
			{Type: "int", FromSignal: true, FromSignalIdx: 1},
			{Type: "int", FromSignal: true, FromSignalIdx: 0},
			{Value: "edited"},
		},
	}}

	src, err := EmitFile(reg, doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	want := `grid1.SubscribeCellEdited(func(v0 int, v1 int) { page.HandleCellEdit(v1, v0, "edited") })`
	if !strings.Contains(string(src), want) {
		t.Errorf("emitted subscribe missing swapped-payload closure:\nwant: %s\n--- got ---\n%s", want, src)
	}

	parsed, err := goread.ParseSource("page.glimmer.go", src, reg)
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	w := parsed.Wires[0]
	if w.Args[0].FromSignalIdx != 1 || w.Args[1].FromSignalIdx != 0 {
		t.Errorf("swap round-trip: want idx[1,0], got [%d,%d]",
			w.Args[0].FromSignalIdx, w.Args[1].FromSignalIdx)
	}
}

// TestSpliceStripsLegacyWireFunc verifies the migration path: an existing
// *.glimmer.go file with a top-level Wire(root) function has those wires
// loaded into doc.Wires by goread and re-emitted inside Build() on save.
// The Wire() function is stripped.
func TestSpliceStripsLegacyWireFunc(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "page.glimmer.go")
	legacy := `package main

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type Page struct {
	*core.BaseWidget
}

func (page *Page) Build() {
	btn1 := inputs.NewButton("btn1", "Go")
	page.AddChild(btn1)
	sw1 := inputs.NewStackedWidget("sw1")
	page.AddChild(sw1)
}

// Wire attaches signal subscriptions between widgets in root.
func Wire(root core.Widget) {
	btn1 := core.MustFind[*inputs.Button](root, "btn1")
	sw1 := core.MustFind[*inputs.StackedWidget](root, "sw1")

	btn1.SubscribeClicked(func() { sw1.Select(2) })
}
`
	if err := os.WriteFile(path, []byte(legacy), 0o644); err != nil {
		t.Fatalf("seed legacy file: %v", err)
	}

	// goread should load the wire from Wire().
	doc, err := goread.Parse(path, catalog.New())
	if err != nil {
		t.Fatalf("goread.Parse: %v", err)
	}
	if len(doc.Wires) != 1 {
		t.Fatalf("expected 1 wire loaded from legacy Wire(), got %d", len(doc.Wires))
	}

	// Save round-trip: the new file must keep the wire inside Build() and
	// have no top-level Wire() function.
	if err := Save(path, doc, catalog.New()); err != nil {
		t.Fatalf("Save: %v", err)
	}
	out, _ := os.ReadFile(path)
	got := string(out)
	if strings.Contains(got, "func Wire(") {
		t.Errorf("legacy Wire() function was not stripped:\n%s", got)
	}
	if !strings.Contains(got, "btn1.SubscribeClicked(func() { sw1.Select(2) })") {
		t.Errorf("subscribe not preserved in Build:\n%s", got)
	}
}

// TestRoundTrip_ButtonGroupMembers covers per-member ButtonGroup editing:
// a label-only member emits a bare bg.AddButton(...), a member with an
// icon/onClick captures the result and follows with SetStartIcon /
// SubscribeClicked, and parsing it all back recovers the same members.
func TestRoundTrip_ButtonGroupMembers(t *testing.T) {
	doc := models.New()
	doc.Root.Props = map[string]interface{}{"layout": "Vertical"}
	doc.AddChild("root", models.NodeJSON{
		Type: "ButtonGroup", ID: "bg1",
		Props: map[string]interface{}{
			"Variant": "ButtonOutlined",
			"members": []interface{}{
				map[string]interface{}{"Label": "Bold"},
				map[string]interface{}{"Label": "Italic", "Icon": "format_italic", "OnClick": "toggleItalic"},
			},
		},
	})

	src, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	for _, want := range []string{
		`bg1.AddButton("bg1_btn_0", "Bold")`,
		`bg1_b1 := bg1.AddButton("bg1_btn_1", "Italic")`,
		`bg1_b1.SetStartIcon("format_italic")`,
		`bg1_b1.SubscribeClicked(toggleItalic)`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("emitted source missing %q:\n%s", want, got)
		}
	}

	parsed, err := goread.ParseSource("page.glimmer.go", src, catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v\n--- emitted ---\n%s", err, src)
	}
	if len(parsed.Root.Children) != 1 {
		t.Fatalf("expected 1 child, got %d", len(parsed.Root.Children))
	}
	bg := parsed.Root.Children[0]
	if bg.Type != "ButtonGroup" {
		t.Fatalf("expected ButtonGroup child, got %s", bg.Type)
	}
	// The Variant enum converges onto the unified VariantName on parse (the
	// enum→catalog migration): ButtonOutlined → the "Outlined" ButtonGroup variant.
	if bg.Props["VariantName"] != "Outlined" {
		t.Errorf("Variant round-trip: got VariantName=%v Variant=%v", bg.Props["VariantName"], bg.Props["Variant"])
	}
	members, _ := bg.Props["members"].([]interface{})
	if len(members) != 2 {
		t.Fatalf("expected 2 members, got %d (%+v)", len(members), bg.Props["members"])
	}
	m0, _ := members[0].(map[string]interface{})
	if m0["Label"] != "Bold" {
		t.Errorf("member 0 Label: got %v", m0["Label"])
	}
	m1, _ := members[1].(map[string]interface{})
	if m1["Label"] != "Italic" || m1["Icon"] != "format_italic" || m1["OnClick"] != "toggleItalic" {
		t.Errorf("member 1 round-trip: got %+v", m1)
	}
}

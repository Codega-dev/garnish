package pagegen

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
)

// resolveBlock resolves one block under a fresh registry and returns the page
// builder (for its gaps and bindables) with the nodes it produced.
func resolveBlockForTest(t *testing.T, entities []EntitySpec, b Block) (*pageBuilder, []models.NodeJSON) {
	t.Helper()
	res := NewResolver(catalog.New(), entities)
	pb := &pageBuilder{res: res, ids: map[string]bool{"root": true}, typeName: "P"}
	return pb, pb.resolveBlock(b, "P")
}

func gapMentions(gaps []Gap, kind GapKind, contains string) bool {
	for _, g := range gaps {
		if g.Kind == kind && strings.Contains(g.Context, contains) {
			return true
		}
	}
	return false
}

// The section scaffold keeps what its block said: the variant (through the
// same lookup every catalog widget gets), its own spacing, and a fixed size
// as a hint the emitter writes as a literal.
func TestScaffoldKeepsVariantSpacingAndSize(t *testing.T) {
	_, nodes := resolveBlockForTest(t, nil, Block{Primitive: "Container", Props: map[string]any{
		"id": "strip", "Variant": "Outlined", "layout": "horizontal",
		"spacing": "space:4", FieldFixedH: 160, FieldFixedW: 0,
	}})
	n := nodes[0]
	if n.ID != "strip" || n.Type != "Container" {
		t.Fatalf("node = %s %s", n.Type, n.ID)
	}
	if n.Props["VariantName"] != "Outlined" {
		t.Errorf("variant = %v, want Outlined", n.Props["VariantName"])
	}
	if n.Props["layout"] != "Horizontal" || n.Props["spacing"] != "space:4" {
		t.Errorf("layout/spacing = %v / %v, want Horizontal / space:4", n.Props["layout"], n.Props["spacing"])
	}
	hints, _ := n.Props["hints"].(map[string]interface{})
	if hints[FieldFixedH] != 160 {
		t.Errorf("hints = %v, want fixedH 160", hints)
	}
	if _, ok := hints[FieldFixedW]; ok {
		t.Errorf("a zero width is not a request: %v", hints)
	}

	// A row scaffold is the same, horizontal.
	_, nodes = resolveBlockForTest(t, nil, Block{Primitive: "Row", Props: map[string]any{"id": "r", "variant": "Filled"}})
	if nodes[0].Props["layout"] != "Horizontal" || nodes[0].Props["VariantName"] != "Filled" {
		t.Errorf("row = %v", nodes[0].Props)
	}
}

// A variant the catalog does not know is a gap and the container keeps its
// default look — it is never dropped without a word.
func TestScaffoldUnknownVariantGaps(t *testing.T) {
	pb, nodes := resolveBlockForTest(t, nil, Block{Primitive: "Container", Props: map[string]any{"id": "x", "Variant": "Sparkly"}})
	if _, set := nodes[0].Props["VariantName"]; set {
		t.Errorf("an unknown variant was applied: %v", nodes[0].Props)
	}
	if !gapMentions(pb.gaps, GapAmbiguous, `no variant "Sparkly"`) {
		t.Errorf("gaps = %v, want the unknown variant", pb.gaps)
	}
}

// A scaffold with none of this still gets the old defaults.
func TestScaffoldDefaultsUnchanged(t *testing.T) {
	_, nodes := resolveBlockForTest(t, nil, Block{Primitive: "Section", Props: map[string]any{"id": "s"}})
	n := nodes[0]
	if n.Props["spacing"] != 8 || n.Props["layout"] != "Vertical" {
		t.Errorf("defaults = %v", n.Props)
	}
	if _, ok := n.Props["hints"]; ok {
		t.Errorf("hints appeared from nowhere: %v", n.Props["hints"])
	}
}

func TestSizeHints(t *testing.T) {
	cases := []struct {
		name  string
		props map[string]any
		want  map[string]any
	}{
		{"none", map[string]any{"x": 1}, nil},
		{"int", map[string]any{FieldFixedH: 160}, map[string]any{FieldFixedH: 160}},
		{"json number", map[string]any{FieldFixedW: float64(400)}, map[string]any{FieldFixedW: 400}},
		{"int64", map[string]any{FieldFixedH: int64(24)}, map[string]any{FieldFixedH: 24}},
		{"zero and negative are not sizes", map[string]any{FieldFixedH: 0, FieldFixedW: -3}, nil},
		{"a string is not a size", map[string]any{FieldFixedH: "tall"}, nil},
		{"both", map[string]any{FieldFixedW: 10, FieldFixedH: 20}, map[string]any{FieldFixedW: 10, FieldFixedH: 20}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := sizeHints(tc.props)
			if len(got) != len(tc.want) {
				t.Fatalf("hints = %v, want %v", got, tc.want)
			}
			for k, v := range tc.want {
				if got[k] != v {
					t.Errorf("hint %s = %v, want %v", k, got[k], v)
				}
			}
		})
	}
}

func titlesOf(t *testing.T, n models.NodeJSON) []string {
	t.Helper()
	cols, _ := n.Props["Columns"].([]any)
	var out []string
	for _, c := range cols {
		m, _ := c.(map[string]any)
		title, _ := m["Title"].(string)
		out = append(out, title)
	}
	return out
}

func tableEntity(kind EntityKind) []EntitySpec {
	return []EntitySpec{{Kind: kind, Name: "jobs", Fields: []FieldSpec{
		{Name: "label", SQLType: "text"}, {Name: "createdAt", SQLType: "timestamp"}, {Name: "state", SQLType: "text"},
	}}}
}

// A table's `columns` are its headers, exactly: nothing a bound entity has
// adds to or renames them, and punctuation survives (no humanizing).
func TestDesignTreeKeepsTheDesignsTitles(t *testing.T) {
	titles := []any{"Job", "Wait/Elapsed", "Fits"}
	_, nodes := resolveBlockForTest(t, nil, Block{Primitive: "Tree", Props: map[string]any{
		"id": "t", "columns": titles, "rows": []any{map[string]any{"Label": "a", "Texts": []any{"1", "2"}}},
	}})
	if got := strings.Join(titlesOf(t, nodes[0]), "|"); got != "Job|Wait/Elapsed|Fits" {
		t.Errorf("titles = %q", got)
	}
	if rows, _ := nodes[0].Props["Rows"].([]any); len(rows) != 1 {
		t.Errorf("static rows were not kept: %v", nodes[0].Props["Rows"])
	}
	cols := nodes[0].Props["Columns"].([]any)
	if _, sortable := cols[0].(map[string]any)["Sortable"]; sortable {
		t.Error("a column the design did not ask to sort became sortable")
	}

	// No entity and no rows: the headers stand, with the old honest gap.
	pb, nodes := resolveBlockForTest(t, nil, Block{Primitive: "Tree", Props: map[string]any{"id": "u", "columns": titles}})
	if len(titlesOf(t, nodes[0])) != 3 || !gapMentions(pb.gaps, GapUnboundField, "no entity") {
		t.Errorf("static headers: %v, gaps %v", titlesOf(t, nodes[0]), pb.gaps)
	}
}

// A table binds only when every title names a field of its entity; the binding
// keeps the design's headers. A title with no field behind it leaves the table
// unbound and gaps — it never binds a subset, whose columns would no longer
// line up with the dataset's.
func TestDesignTreeBindsOnlyWhenEveryTitleMatches(t *testing.T) {
	pb, nodes := resolveBlockForTest(t, tableEntity(EntityTable), Block{Primitive: "Tree", Entity: "jobs", Props: map[string]any{
		"id": "t", "columns": []any{"Label", "Created At"},
	}})
	if len(pb.bindables) != 1 || strings.Join(pb.bindables[0].Fields, ",") != "label,createdAt" {
		t.Fatalf("bindables = %+v, want one over label,createdAt", pb.bindables)
	}
	if got := strings.Join(titlesOf(t, nodes[0]), "|"); got != "Label|Created At" {
		t.Errorf("titles = %q", got)
	}

	pb, nodes = resolveBlockForTest(t, tableEntity(EntityTable), Block{Primitive: "Tree", Entity: "jobs", Props: map[string]any{
		"id": "t", "columns": []any{"Label", "Wait", "Fits"},
	}})
	if len(pb.bindables) != 0 {
		t.Errorf("a table with unmatched titles bound anyway: %+v", pb.bindables)
	}
	if got := strings.Join(titlesOf(t, nodes[0]), "|"); got != "Label|Wait|Fits" {
		t.Errorf("titles = %q", got)
	}
	stray := 0
	for _, g := range pb.gaps {
		if strings.Contains(g.Context, "matches no field of entity") {
			stray++
		}
	}
	if stray != 2 {
		t.Errorf("stray-title gaps = %d, want 2 (Wait, Fits): %v", stray, pb.gaps)
	}
}

// A push source is never matched against: its titles are the design's alone.
func TestDesignTreeOverAPushSourceBindsNothing(t *testing.T) {
	pb, nodes := resolveBlockForTest(t, tableEntity(EntityRPC), Block{Primitive: "Tree", Entity: "jobs", Props: map[string]any{
		"id": "t", "columns": []any{"Whatever", "The Design Says"},
	}})
	if len(pb.bindables) != 0 || len(pb.gaps) != 0 {
		t.Errorf("rpc table: bindables %+v, gaps %v", pb.bindables, pb.gaps)
	}
	if got := strings.Join(titlesOf(t, nodes[0]), "|"); got != "Whatever|The Design Says" {
		t.Errorf("titles = %q", got)
	}
}

func TestDesignTreeNamesAnEntityTheSpecLacks(t *testing.T) {
	pb, nodes := resolveBlockForTest(t, nil, Block{Primitive: "Tree", Entity: "ghost", Props: map[string]any{
		"id": "t", "columns": []any{"A"},
	}})
	if len(titlesOf(t, nodes[0])) != 1 || !gapMentions(pb.gaps, GapUnboundField, `entity "ghost" is not in the spec`) {
		t.Errorf("titles %v, gaps %v", titlesOf(t, nodes[0]), pb.gaps)
	}
}

// Without `columns` a bound table keeps today's entity-derived columns.
func TestTreeWithoutColumnsKeepsEntityColumns(t *testing.T) {
	pb, nodes := resolveBlockForTest(t, tableEntity(EntityTable), Block{Primitive: "Tree", Entity: "jobs", Props: map[string]any{"id": "t"}})
	if got := strings.Join(titlesOf(t, nodes[0]), "|"); got != "Label|State" {
		t.Errorf("titles = %q, want the entity's displayable fields (the plumbing createdAt is not one)", got)
	}
	if len(pb.bindables) != 1 {
		t.Errorf("bindables = %+v", pb.bindables)
	}
}

func TestColumnTitles(t *testing.T) {
	got := columnTitles(map[string]any{"columns": []any{"A", " ", "B", 3}})
	if strings.Join(got, ",") != "A,B" {
		t.Errorf("titles = %v", got)
	}
	if columnTitles(nil) != nil {
		t.Error("nil props have titles")
	}
}

// A card in a Stepper sits inside a plain container that carries the step:
// the reader restores a step's label only for a catalog widget, and a card is
// opaque to it. A catalog widget stays the step itself.
func TestStepperWrapsCardsButNotCatalogWidgets(t *testing.T) {
	reg := catalog.New()
	reg.Register(&catalog.Entry{Type: "PaneCard", Constructor: "NewPaneCard", Qualifier: "cards", GoType: "*cards.PaneCard"})
	res := NewResolver(reg, nil)
	pb := &pageBuilder{res: res, ids: map[string]bool{"root": true}, typeName: "P"}
	nodes := pb.resolveBlock(Block{Primitive: "Stepper", Props: map[string]any{"id": "rail", "steps": []any{"One", "Two"}},
		Children: []Block{
			{Primitive: "PaneCard", Props: map[string]any{"id": "pane"}},
			{Primitive: "Label", Props: map[string]any{"id": "plain"}},
		}}, "P")
	steps := nodes[0].Children
	if len(steps) != 2 {
		t.Fatalf("steps = %d", len(steps))
	}
	if steps[0].Type != "Container" || steps[0].ID != "pane-step" || steps[0].Props["stepLabel"] != "One" {
		t.Errorf("card step = %s %s %v, want a container carrying the label", steps[0].Type, steps[0].ID, steps[0].Props["stepLabel"])
	}
	if len(steps[0].Children) != 1 || steps[0].Children[0].Type != "PaneCard" || steps[0].Children[0].ID != "pane" {
		t.Errorf("the wrapper does not hold the card: %+v", steps[0].Children)
	}
	if steps[1].Type != "Label" || steps[1].Props["stepLabel"] != "Two" {
		t.Errorf("catalog step = %s %v", steps[1].Type, steps[1].Props["stepLabel"])
	}
}

// A mixed toolbar row builds a real inputs.Toolbar holding every child
// section — buttons, combos, number inputs, separators, nested groups —
// never a row of Buttons stamped from labels. (ButtonGroup renders only
// Button children, so the old toolbar-actions alias silently lost
// everything else; the actions composite keeps its meaning.)
func TestToolbarCompositeKeepsEveryChild(t *testing.T) {
	bar := Block{Primitive: "Toolbar", Props: map[string]any{"id": "bar"}, Children: []Block{
		{Primitive: "Button", Props: map[string]any{"id": "save", "Text": "Save"}},
		{Primitive: "ComboBox", Props: map[string]any{"id": "zoom", "Label": "Zoom", "Options": []any{"50%", "100%"}}},
		{Primitive: "NumberInput", Props: map[string]any{"id": "size", "Label": "Size"}},
		{Primitive: "Separator", Props: map[string]any{"id": "div"}},
		{Primitive: "ButtonGroup", Props: map[string]any{"id": "hist", "members": []any{"Undo", "Redo"}}},
	}}
	pb, nodes := resolveBlockForTest(t, nil, bar)
	if len(nodes) != 1 {
		t.Fatalf("toolbar resolved to %d nodes, want 1", len(nodes))
	}
	n := nodes[0]
	if n.Type != "Toolbar" || n.ID != "bar" {
		t.Fatalf("node = %s %s, want Toolbar bar", n.Type, n.ID)
	}
	wantTypes := []string{"Button", "ComboBox", "NumberInput", "Separator", "ButtonGroup"}
	if len(n.Children) != len(wantTypes) {
		t.Fatalf("children = %d, want %d (%v)", len(n.Children), len(wantTypes), wantTypes)
	}
	for i, want := range wantTypes {
		if n.Children[i].Type != want {
			t.Errorf("child %d = %s, want %s (every section must survive)", i, n.Children[i].Type, want)
		}
	}
	if len(pb.gaps) != 0 {
		t.Errorf("unexpected gaps: %v", pb.gaps)
	}

	// End to end: the emitted page constructs an inputs.Toolbar holding
	// the ComboBox — not a Container row of Buttons.
	_, _, src := resolveAndEmit(t, PageSpec{Pages: []PageLayout{{
		Name: "Mix",
		Root: Block{Primitive: "Page", Children: []Block{bar}},
	}}})
	for _, want := range []string{
		`inputs.NewToolbar("mix-bar")`,
		`inputs.NewComboBox("mix-zoom"`,
		`mix_bar.AddChild(mix_zoom)`,
		`mix_bar.AddChild(mix_save)`,
		`mix_bar.AddChild(mix_size)`,
		`mix_bar.AddChild(mix_div)`,
		`mix_bar.AddChild(mix_hist)`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q\n%s", want, src)
		}
	}
	if strings.Contains(src, `inputs.NewContainer("mix-bar"`) {
		t.Errorf("the toolbar fell back to a Container row:\n%s", src)
	}
}

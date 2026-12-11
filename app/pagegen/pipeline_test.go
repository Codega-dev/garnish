package pagegen

import (
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
)

func designLayout(name string, root Block) PageLayout {
	return PageLayout{Name: name, Root: root, FromDesign: true}
}

// A design layout emits each block's id exactly as the design wrote it, and
// holds the root block as a widget. The same spec through ResolvePage still
// prefixes ids with the page name and folds the root into the receiver — the
// path that every layout not built from a design keeps.
func TestResolveDesignPageKeepsIDsAndRoot(t *testing.T) {
	root := Block{Primitive: "Container", Props: map[string]any{"id": "main-page", "layout": "vertical"}, Children: []Block{
		{Primitive: "Label", Props: map[string]any{"id": "main-title", "text": "Hi"}},
		{Primitive: "Button", Props: map[string]any{"id": "go", "text": "Go"}},
	}}
	layout := designLayout("Workbench", root)

	page, gaps := NewResolver(catalog.New(), nil).resolveDesignPage(layout)
	if len(gaps) != 0 {
		t.Fatalf("gaps = %v", gaps)
	}
	if page.TypeName != "Workbench" || page.FileName != "workbench.glimmer.go" {
		t.Errorf("identity = %s / %s", page.TypeName, page.FileName)
	}
	top := page.Document.Root.Children
	if len(top) != 1 || top[0].ID != "main-page" || top[0].Type != "Container" {
		t.Fatalf("receiver children = %+v, want the root row as the one child", top)
	}
	var ids []string
	for _, c := range top[0].Children {
		ids = append(ids, c.ID)
	}
	if strings.Join(ids, " ") != "main-title go" {
		t.Errorf("children ids = %v, want the design's, unprefixed", ids)
	}
	if page.Document.Root.Props["spacing"] != 0 {
		t.Errorf("the receiver only hosts the root; spacing = %v", page.Document.Root.Props["spacing"])
	}

	old, _ := NewResolver(catalog.New(), nil).ResolvePage(PageLayout{Name: "Workbench", Root: root})
	if len(old.Document.Root.Children) != 2 || old.Document.Root.Children[0].ID != "workbench-main-title" {
		t.Errorf("ResolvePage changed: %+v", old.Document.Root.Children)
	}
}

// An id the build cannot keep as written is a gap that says what it became —
// it is never changed silently.
func TestResolveDesignPageReportsIDsItCannotKeep(t *testing.T) {
	root := Block{Primitive: "Container", Props: map[string]any{"id": "page"}, Children: []Block{
		{Primitive: "Label", Props: map[string]any{"id": "Mixed_Case"}},
		{Primitive: "Label", Props: map[string]any{"id": "root"}},
		{Primitive: "Label", Props: map[string]any{"id": "twin"}},
		{Primitive: "Label", Props: map[string]any{"id": "twin"}},
	}}
	page, gaps := NewResolver(catalog.New(), nil).resolveDesignPage(designLayout("P", root))
	if !gapMentions(gaps, GapAmbiguous, `"Mixed_Case" is not a normalised widget id; it is emitted as "mixed-case"`) {
		t.Errorf("gaps = %v, want the rewritten id named", gaps)
	}
	if !gapMentions(gaps, GapAmbiguous, `"root" belongs to the page's root; it is emitted as "root-2"`) {
		t.Errorf("gaps = %v, want the reserved id named", gaps)
	}
	var ids []string
	for _, c := range page.Document.Root.Children[0].Children {
		ids = append(ids, c.ID)
	}
	if strings.Join(ids, " ") != "mixed-case root-2 twin twin-2" {
		t.Errorf("ids = %v", ids)
	}
}

// The page's own name reserves nothing: a row may be called what the page is.
func TestResolveDesignPageLetsARowShareThePagesName(t *testing.T) {
	root := Block{Primitive: "Container", Props: map[string]any{"id": "gpu-rule-form"}}
	page, gaps := NewResolver(catalog.New(), nil).resolveDesignPage(designLayout("gpu_rule_form", root))
	if len(gaps) != 0 || page.Document.Root.Children[0].ID != "gpu-rule-form" {
		t.Errorf("id = %q, gaps = %v", page.Document.Root.Children[0].ID, gaps)
	}
	reg := catalog.New()
	if _, _, err := EmitPage(reg, page, "cards"); err != nil {
		t.Fatalf("a row named for its card does not survive the writer's gate: %v", err)
	}
}

// A splitter's orientation reaches the emitter as the constructor's argument,
// and the blocks the caller passed are not rewritten to get it there.
func TestResolveDesignPageSetsSplitterOrientation(t *testing.T) {
	root := Block{Primitive: "Container", Props: map[string]any{"id": "page"}, Children: []Block{
		{Primitive: "Splitter", Props: map[string]any{"id": "split", "Ratio": 0.7, "Orientation": "SplitterHorizontal"}, Children: []Block{
			{Primitive: "Label", Props: map[string]any{"id": "a"}},
			{Primitive: "Label", Props: map[string]any{"id": "b"}},
		}},
	}}
	page, gaps := NewResolver(catalog.New(), nil).resolveDesignPage(designLayout("P", root))
	if len(gaps) != 0 {
		t.Fatalf("gaps = %v", gaps)
	}
	split := page.Document.FindByID("split")
	if split == nil || split.Props["Orientation"] != "SplitterHorizontal" || split.Props["Ratio"] != 0.7 {
		t.Fatalf("splitter = %+v", split)
	}
	if _, swallowed := split.Props["layout"]; swallowed {
		t.Errorf("the orientation was read as a layout direction: %v", split.Props)
	}
	if root.Children[0].Props["Orientation"] != "SplitterHorizontal" {
		t.Error("the caller's block lost its orientation")
	}
	src, _, err := EmitPage(catalog.New(), page, "pages")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(src), `inputs.NewSplitter("split", inputs.SplitterHorizontal)`) {
		t.Errorf("orientation not in the constructor:\n%s", src)
	}
}

// An orientation that is not a constant name stays what it was — the layout
// direction hint a splitter's children may have been given.
func TestDetachOrientationsLeavesOtherSpellings(t *testing.T) {
	b := Block{Primitive: "Splitter", Props: map[string]any{"id": "s", "orientation": "vertical"}}
	out, held := detachOrientations(b, map[string]string{})
	if len(held) != 0 || !reflect.DeepEqual(out.Props, b.Props) {
		t.Errorf("held %v, props %v", held, out.Props)
	}
}

// A card layout is its own file in package cards, and a page constructs it by
// type name where the placeholder block sat; the card's rows keep their ids.
func TestGenerateCardLayoutsAndPlaceholders(t *testing.T) {
	spec := PageSpec{Pages: []PageLayout{
		{Name: "dash", FromDesign: true, Root: Block{Primitive: "Container", Props: map[string]any{"id": "dash-root"}, Children: []Block{
			{Primitive: "Label", Props: map[string]any{"id": "dash-title", "text": "Dash"}},
			{Primitive: "Pane", Props: map[string]any{"id": "pane-card"}},
		}}},
		{Name: "pane", Card: true, FromDesign: true, Root: Block{Primitive: "Container", Props: map[string]any{"id": "pane-root"}, Children: []Block{
			{Primitive: "Button", Props: map[string]any{"id": "pane-go", "text": "Go"}},
		}}},
	}}
	res, gaps, err := Generate(spec, Options{Package: "pages"})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(res.Pages) != 2 {
		t.Fatalf("pages = %d, want the page then its card", len(res.Pages))
	}
	page, card := res.Pages[0], res.Pages[1]
	if page.Page.FileName != "dash.glimmer.go" || card.Page.FileName != "cards/pane.glimmer.go" {
		t.Errorf("files = %s, %s", page.Page.FileName, card.Page.FileName)
	}
	if card.Page.TypeName != "Pane" || card.Page.Name != "pane" {
		t.Errorf("card identity = %s / %s", card.Page.TypeName, card.Page.Name)
	}
	ps, cs := string(page.Source), string(card.Source)
	for _, want := range []string{`pane_card := cards.NewPane("pane-card")`, `dash_root.AddChild(pane_card)`, `"example.com/garnish/cards"`, "package pages\n"} {
		if !strings.Contains(ps, want) {
			t.Errorf("page missing %q:\n%s", want, ps)
		}
	}
	for _, want := range []string{"package cards\n", "func (pane *Pane) Build()", `pane_root := inputs.NewContainer("pane-root")`, `pane.AddChild(pane_root)`, `("pane-go"`} {
		if !strings.Contains(cs, want) {
			t.Errorf("card missing %q:\n%s", want, cs)
		}
	}
	if strings.Contains(cs, "cards.NewPane") || strings.Contains(cs, "example.com/garnish/cards") {
		t.Errorf("a card constructs or imports itself:\n%s", cs)
	}
	if strings.Contains(ps, "pane-go") {
		t.Error("the card's rows stayed in the page")
	}
	for _, g := range gaps {
		if g.Kind == GapUnknownWidget {
			t.Errorf("the card was not resolvable: %v", g)
		}
	}

	// A second build of the same spec writes the same files: registering the
	// card as a project widget the first time must not change the second.
	again, _, err := Generate(spec, Options{Package: "pages"})
	if err != nil {
		t.Fatal(err)
	}
	for i := range res.Pages {
		if string(again.Pages[i].Source) != string(res.Pages[i].Source) {
			t.Errorf("%s differs between two builds", res.Pages[i].Page.FileName)
		}
	}
}

// Cards may host cards: a card layout resolves its own placeholders, and a
// card in package cards calls the neighbour unqualified.
func TestGenerateCardInsideACard(t *testing.T) {
	spec := PageSpec{Pages: []PageLayout{
		{Name: "outer", Card: true, FromDesign: true, Root: Block{Primitive: "Container", Props: map[string]any{"id": "outer-root"}, Children: []Block{
			{Primitive: "Inner", Props: map[string]any{"id": "inner-card"}},
		}}},
		{Name: "inner", Card: true, FromDesign: true, Root: Block{Primitive: "Container", Props: map[string]any{"id": "inner-root"}}},
	}}
	res, _, err := Generate(spec, Options{Package: "pages"})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	outer := string(res.Pages[0].Source)
	if !strings.Contains(outer, `NewInner("inner-card")`) || strings.Contains(outer, "cards.NewInner") || strings.Contains(outer, "example.com/garnish/cards") {
		t.Errorf("a card in package cards must call its neighbour unqualified:\n%s", outer)
	}
}

// Push sources: a record type per source and file, one setter per bound
// region, typed by cardinality; nothing is queried, and a source that no
// block reads leaves no trace in the page.
func TestGeneratePushSetters(t *testing.T) {
	feed := EntitySpec{Kind: EntityRPC, Name: "feed", Fields: []FieldSpec{
		{Name: "title", SQLType: "text"}, {Name: "count", SQLType: "integer"}, {Name: "ratio", SQLType: "number"},
		{Name: "live", SQLType: "boolean"}, {Name: "at", SQLType: "timestamp"}, {Name: "blob", SQLType: "json"},
		{Name: "mode", SQLType: "enum(a,b)"},
	}}
	unused := EntitySpec{Kind: EntityRPC, Name: "unused", Fields: []FieldSpec{{Name: "x", SQLType: "text"}}}
	spec := PageSpec{
		Entities: []EntitySpec{feed, unused},
		Pages: []PageLayout{{Name: "board", FromDesign: true, Root: Block{Primitive: "Container", Props: map[string]any{"id": "board-root"}, Children: []Block{
			{Primitive: "Label", Entity: "feed", Source: "feed.title", Cardinality: "one", Props: map[string]any{"id": "headline"}},
			{Primitive: "Tree", Entity: "feed", Source: "feed.items", Cardinality: "list", Props: map[string]any{"id": "items"}},
		}}}},
	}
	res, gaps, err := Generate(spec, Options{Package: "pages"})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if strings.TrimSpace(res.Schema.DSL) != "" && strings.Contains(res.Schema.DSL, "table") {
		t.Errorf("a push source reached the schema:\n%s", res.Schema.DSL)
	}
	for _, g := range gaps {
		if g.Kind == GapUnboundField {
			t.Errorf("a push region was reported unbound: %v", g)
		}
	}
	src := string(res.Pages[0].Source)
	for _, want := range []string{
		"type BoardFeedRecord struct",
		"func (board *Board) SetHeadline(v BoardFeedRecord)",
		"func (board *Board) SetItems(v []BoardFeedRecord)",
		`core.FindByID(board, "headline").(*inputs.Label)`,
		`core.FindByID(board, "items").(*inputs.Tree)`,
		"// SetItems receives what items shows from feed.items (rpc source feed).",
		`"github.com/ricochet2200/glimmer/core"`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("missing %q:\n%s", want, src)
		}
	}
	for field, goType := range map[string]string{"Title": "string", "Count": "int", "Ratio": "float64", "Live": "bool", "At": "string", "Blob": "any", "Mode": "string"} {
		if !strings.Contains(src, "\t"+field+" ") || !strings.Contains(src, goType) {
			t.Errorf("record field %s %s missing", field, goType)
		}
	}
	if strings.Contains(src, "Unused") {
		t.Errorf("a source no block reads left a record behind:\n%s", src)
	}
	for _, banned := range []string{"models.Dataset", "gqlsource", "bindData"} {
		if strings.Contains(src, banned) {
			t.Errorf("%s in a push-only page", banned)
		}
	}
}

// Two files of package cards that read one source must not declare one name
// twice: the record type carries the file's own type.
func TestPushRecordTypesAreUniquePerFile(t *testing.T) {
	feed := EntitySpec{Kind: EntityRPC, Name: "feed", Fields: []FieldSpec{{Name: "title", SQLType: "text"}}}
	card := func(name string) PageLayout {
		return PageLayout{Name: name, Card: true, FromDesign: true, Root: Block{Primitive: "Label", Entity: "feed", Source: "feed.title",
			Props: map[string]any{"id": name + "-title"}}}
	}
	res, _, err := Generate(PageSpec{Entities: []EntitySpec{feed}, Pages: []PageLayout{card("one"), card("two")}}, Options{})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if !strings.Contains(string(res.Pages[0].Source), "type OneFeedRecord struct") || !strings.Contains(string(res.Pages[1].Source), "type TwoFeedRecord struct") {
		t.Errorf("record types are not per file:\n%s\n%s", res.Pages[0].Source, res.Pages[1].Source)
	}
}

// A region that is not in the built page cannot get a setter; the gap says so.
func TestAppendPushReportsAMissingRegion(t *testing.T) {
	reg := catalog.New()
	page, _ := NewResolver(reg, nil).resolveDesignPage(designLayout("P", Block{Primitive: "Container", Props: map[string]any{"id": "here"}}))
	src, _, err := EmitPage(reg, page, "pages")
	if err != nil {
		t.Fatal(err)
	}
	e := EntitySpec{Kind: EntityRPC, Name: "feed", Fields: []FieldSpec{{Name: "a", SQLType: "text"}}}
	out, gaps, err := appendPush(reg, page, "pages", src, []pushRegion{{id: "gone", source: "feed.a", entity: e}})
	if err != nil {
		t.Fatal(err)
	}
	if !gapMentions(gaps, GapUnboundField, `push region "gone" is not in the built page`) {
		t.Errorf("gaps = %v", gaps)
	}
	if strings.Contains(string(out), "SetGone") {
		t.Error("a setter was written for a widget that is not there")
	}
}

func TestAddImports(t *testing.T) {
	src := []byte("package p\n\nimport (\n\t\"b\"\n\t\"d\"\n)\n\nvar x = 1\n")
	out, err := addImports(src, "c", "a", "b")
	if err != nil {
		t.Fatal(err)
	}
	if want := "package p\n\nimport (\n\t\"a\"\n\t\"b\"\n\t\"c\"\n\t\"d\"\n)\n\nvar x = 1\n"; string(out) != want {
		t.Errorf("out = %q, want %q", out, want)
	}
	if again, _ := addImports(out, "a", "c"); string(again) != string(out) {
		t.Error("addImports is not idempotent")
	}
	if _, err := addImports([]byte("package p\n"), "a"); err == nil {
		t.Error("a file with no import block was accepted")
	}
}

// The binder rebuilds a bound table's columns from the entity's field names;
// the design's headers are put back, spelling and all.
func TestGenerateRestoresDesignHeadersOnABoundTable(t *testing.T) {
	spec := PageSpec{
		Entities: []EntitySpec{{Kind: EntityTable, Name: "jobs", Fields: []FieldSpec{
			{Name: "label", SQLType: "text"}, {Name: "state", SQLType: "text"}}}},
		Pages: []PageLayout{{Name: "board", FromDesign: true, Root: Block{Primitive: "Container", Props: map[string]any{"id": "root-box"}, Children: []Block{
			{Primitive: "Tree", Entity: "jobs", Source: "jobs.label", Cardinality: "list", Props: map[string]any{"id": "jobs-tree", "columns": []any{"LABEL", "State"}}},
		}}}},
	}
	res, _, err := Generate(spec, Options{})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	src := string(res.Pages[0].Source)
	if !strings.Contains(src, `Title: "LABEL"`) || strings.Contains(src, `Title: "Label"`) {
		t.Errorf("the binder renamed the design's headers:\n%s", src)
	}
	if !strings.Contains(src, "models.Dataset") {
		t.Errorf("a table whose titles all name fields should still bind:\n%s", src)
	}
}

// A chart bound to plain columns would get a dataset the writer drops while
// still writing the data imports — a page its own gate refuses. A design build
// leaves the chart static and the cite in the ledger.
func TestGenerateDesignChartOverTableBindsNothing(t *testing.T) {
	spec := PageSpec{
		Entities: []EntitySpec{{Kind: EntityTable, Name: "samples", Fields: []FieldSpec{{Name: "at", SQLType: "timestamp"}, {Name: "v", SQLType: "number"}}}},
		Pages: []PageLayout{{Name: "board", FromDesign: true, Root: Block{Primitive: "Container", Props: map[string]any{"id": "box"}, Children: []Block{
			{Primitive: "Chart", Entity: "samples", Source: "samples.v", Cardinality: "list", Props: map[string]any{"id": "plot"}},
		}}}},
	}
	res, _, err := Generate(spec, Options{})
	if err != nil {
		t.Fatalf("a design chart over a table broke the writer's gate: %v", err)
	}
	src := string(res.Pages[0].Source)
	if strings.Contains(src, "models.Dataset") || !strings.Contains(src, `charts.NewChart("plot")`) {
		t.Errorf("chart page:\n%s", src)
	}
}

func TestRecordGoType(t *testing.T) {
	for in, want := range map[string]string{
		"text": "string", "": "string", "integer": "int", "bigint": "int", "number": "float64", "numeric": "float64",
		"boolean": "bool", "timestamp": "string", "date": "string", "uuid": "string", "enum(a,b)": "string", "json": "any",
	} {
		if got := recordGoType(in); got != want {
			t.Errorf("recordGoType(%q) = %s, want %s", in, got, want)
		}
	}
}

func TestSplitPushEntities(t *testing.T) {
	tables, rpc := splitPushEntities([]EntitySpec{
		{Name: "A", Kind: EntityTable}, {Name: "Feed Out", Kind: EntityRPC}, {Name: "T", Kind: EntityTicket},
	})
	if len(tables) != 2 || tables[0].Name != "A" || tables[1].Name != "T" {
		t.Errorf("tables = %+v", tables)
	}
	if _, ok := rpc[foldKey("feedOut")]; !ok || len(rpc) != 1 {
		t.Errorf("rpc = %+v, want the push source under its folded name", rpc)
	}
}

func TestSetterName(t *testing.T) {
	for in, want := range map[string]string{"gpu-tree": "SetGpuTree", "a": "SetA", "——": "SetRegion", "x_y-z": "SetXYZ"} {
		if got := setterName(in); got != want {
			t.Errorf("setterName(%q) = %q, want %q", in, got, want)
		}
	}
}

// A page called Runs holding a row "runs": the reader takes the receiver's
// variable for a widget, so the row would read back as a second widget with the
// same identity and the page would not read back at all. The row keeps a
// distinct id, and the gap names it.
func TestResolveDesignPageReceiverNameIsNotARowID(t *testing.T) {
	reg := catalog.New()
	root := Block{Primitive: "Container", Props: map[string]any{"id": "page"}, Children: []Block{
		{Primitive: "Tree", Props: map[string]any{"id": "runs", "columns": []any{"A"}}},
	}}
	page, gaps := NewResolver(reg, nil).resolveDesignPage(designLayout("Runs", root))
	if !gapMentions(gaps, GapAmbiguous, `"runs" is the page receiver's own name`) {
		t.Errorf("gaps = %v", gaps)
	}
	if page.Document.FindByID("runs-2") == nil || page.Document.FindByID("runs") != nil {
		t.Errorf("the row kept the receiver's name: %+v", page.Document.Root.Children)
	}
	if _, _, err := EmitPage(reg, page, "pages"); err != nil {
		t.Errorf("the page does not survive the writer's gate: %v", err)
	}
}

package pagegen

import (
	"strings"
	"testing"
)

// stubLibrary is a controllable TemplateLibrary, so the expansion seam can be
// tested for what it does with a badly behaved implementation. pagegen ships no
// implementation of its own, and a downstream one is exactly the thing that
// will misbehave.
type stubLibrary struct {
	exp   TemplateExpansion
	ok    bool
	ids   []string
	calls int
	// seenEntities records what pagegen handed us, so a test can check the
	// spec's entities actually reach the library.
	seenEntities []EntitySpec
}

func (s *stubLibrary) Expand(layout PageLayout, entities []EntitySpec) (TemplateExpansion, bool) {
	s.calls++
	s.seenEntities = entities
	return s.exp, s.ok
}

func (s *stubLibrary) TemplateIDs() []string { return s.ids }

func onePage(layout PageLayout, lib TemplateLibrary) (*Result, []Gap, error) {
	return Generate(PageSpec{
		Entities: []EntitySpec{{
			Kind: EntityTable, Name: "Thing",
			Fields: []FieldSpec{{Name: "id", SQLType: "uuid", PK: true}, {Name: "label", SQLType: "text"}},
		}},
		Pages: []PageLayout{layout},
	}, Options{Templates: lib})
}

// A library is only consulted for a layout that asks for one. Calling it for
// every page would make an unrelated library a hard dependency of ordinary
// generation.
func TestLibraryIsNotConsultedForAPlainLayout(t *testing.T) {
	lib := &stubLibrary{ok: true}
	_, _, err := onePage(PageLayout{
		Name: "Plain",
		Root: Block{Primitive: "page", Children: []Block{{Primitive: "table", Entity: "Thing"}}},
	}, lib)
	if err != nil {
		t.Fatal(err)
	}
	if lib.calls != 0 {
		t.Errorf("library consulted %d times for a layout that names no template", lib.calls)
	}
}

// The library needs the spec's entities to tell a real binding from one naming
// a table nobody declared.
func TestLibraryReceivesTheSpecsEntities(t *testing.T) {
	lib := &stubLibrary{ok: true, exp: TemplateExpansion{
		Root:       Block{Primitive: "page", Children: []Block{{Primitive: "table", Entity: "Thing"}}},
		TemplateID: "x",
	}}
	if _, _, err := onePage(PageLayout{Name: "P", Template: "x"}, lib); err != nil {
		t.Fatal(err)
	}
	if len(lib.seenEntities) != 1 || lib.seenEntities[0].Name != "Thing" {
		t.Errorf("library saw entities %+v, want the spec's own", lib.seenEntities)
	}
}

// A library that refuses without explaining itself must still produce a gap —
// silence here is a page that came out different from what was asked for with
// nothing to say why.
func TestRefusingLibraryWithNoGapsStillReportsOne(t *testing.T) {
	lib := &stubLibrary{ok: false, ids: []string{"a", "b"}}
	_, gaps, err := onePage(PageLayout{
		Name: "P", Template: "nope",
		Root: Block{Primitive: "page", Children: []Block{{Primitive: "table", Entity: "Thing"}}},
	}, lib)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, g := range gaps {
		if g.Kind == GapUnknownTemplate {
			found = true
			if len(g.Candidates) == 0 {
				t.Error("the synthesised gap offers no candidates")
			}
		}
	}
	if !found {
		t.Errorf("a refusal with no gaps produced none; gaps=%v", gaps)
	}
}

// A library returning an empty expansion must not produce a page that silently
// contains nothing.
func TestEmptyExpansionIsNotSilent(t *testing.T) {
	lib := &stubLibrary{ok: true, exp: TemplateExpansion{TemplateID: "x"}}
	res, _, err := onePage(PageLayout{Name: "P", Template: "x"}, lib)
	if err != nil {
		t.Fatalf("an empty expansion should still assemble: %v", err)
	}
	if res == nil || len(res.Pages) != 1 {
		t.Fatalf("expected one page, got %+v", res)
	}
	// It is allowed to be empty, but it must still be a readable file rather
	// than a crash or a half-written one.
	if len(res.Pages[0].Source) == 0 {
		t.Error("empty expansion produced no source at all")
	}
}

// A library that hands back placeholders must not have them reach the schema:
// nothing should create a table for sample data.
func TestPlaceholdersNeverReachTheSchema(t *testing.T) {
	lib := &stubLibrary{ok: true, exp: TemplateExpansion{
		TemplateID: "x",
		Root:       Block{Primitive: "page", Children: []Block{{Primitive: "table", Entity: "Sample"}}},
		Placeholders: []EntitySpec{{
			Kind: EntityTable, Name: "Sample",
			Fields: []FieldSpec{{Name: "id", SQLType: "uuid", PK: true}, {Name: "sample_col", SQLType: "text"}},
		}},
	}}
	res, _, err := onePage(PageLayout{Name: "P", Template: "x"}, lib)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res.Schema.DSL, "Sample") {
		t.Errorf("a placeholder reached the schema:\n%s", res.Schema.DSL)
	}
	// But it must have reached the resolver, or the widget has no columns.
	if !strings.Contains(string(res.Pages[0].Source), "Sample col") {
		t.Errorf("the placeholder did not reach the resolver:\n%s", res.Pages[0].Source)
	}
	// And its bindable must be marked, or the binder goes looking for a table
	// that does not exist.
	for _, b := range res.Pages[0].Page.Bindables {
		if b.Entity == "Sample" && !b.Placeholder {
			t.Errorf("placeholder bindable is not marked: %+v", b)
		}
	}
}

// Placeholders belong to the page that introduced them. Leaking one into the
// next page's resolver would let one page's sample data shadow another page's
// real entity.
func TestPlaceholdersDoNotLeakBetweenPages(t *testing.T) {
	lib := &stubLibrary{ok: true, exp: TemplateExpansion{
		TemplateID: "x",
		Root:       Block{Primitive: "page", Children: []Block{{Primitive: "table", Entity: "Sample"}}},
		Placeholders: []EntitySpec{{
			Kind: EntityTable, Name: "Sample",
			Fields: []FieldSpec{{Name: "id", SQLType: "uuid", PK: true}, {Name: "sample_col", SQLType: "text"}},
		}},
	}}
	res, _, err := Generate(PageSpec{
		Entities: []EntitySpec{{
			Kind: EntityTable, Name: "Thing",
			Fields: []FieldSpec{{Name: "id", SQLType: "uuid", PK: true}, {Name: "real_col", SQLType: "text"}},
		}},
		Pages: []PageLayout{
			{Name: "Templated", Template: "x"},
			// A plain page naming an entity the FIRST page's placeholder
			// introduced. It must not resolve.
			{Name: "Plain", Root: Block{Primitive: "page", Children: []Block{
				{Primitive: "table", Entity: "Sample"},
			}}},
		},
	}, Options{Templates: lib})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(res.Pages[1].Source), "Sample col") {
		t.Errorf("page 1's placeholder leaked into page 2:\n%s", res.Pages[1].Source)
	}
}

// Supplying both a root and a template is contradictory. The template wins
// because it is the more specific request, but the discarded tree has to be
// reported or real intent vanishes.
func TestRootAndTemplateTogetherIsReported(t *testing.T) {
	lib := &stubLibrary{ok: true, exp: TemplateExpansion{
		TemplateID: "x",
		Root:       Block{Primitive: "page", Children: []Block{{Primitive: "table", Entity: "Thing"}}},
	}}
	_, gaps, err := onePage(PageLayout{
		Name: "P", Template: "x",
		Root: Block{Primitive: "page", Children: []Block{{Primitive: "form", Entity: "Thing"}}},
	}, lib)
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, g := range gaps {
		if g.Kind == GapDropped && strings.Contains(g.Context, "root block") {
			found = true
		}
	}
	if !found {
		t.Errorf("a discarded root block was not reported; gaps=%v", gaps)
	}
}

// A layout asking for a template with no library configured must say so.
// Falling back silently makes a misconfiguration look like a design decision.
func TestNoLibraryIsReportedNotIgnored(t *testing.T) {
	for _, layout := range []PageLayout{
		{Name: "A", Template: "list-detail", Root: Block{Primitive: "page", Children: []Block{{Primitive: "table", Entity: "Thing"}}}},
		{Name: "B", Describe: "a table of things", Root: Block{Primitive: "page", Children: []Block{{Primitive: "table", Entity: "Thing"}}}},
	} {
		_, gaps, err := onePage(layout, nil)
		if err != nil {
			t.Fatal(err)
		}
		var found bool
		for _, g := range gaps {
			if g.Kind == GapUnknownTemplate {
				found = true
			}
		}
		if !found {
			t.Errorf("layout %+v: no gap raised for a missing library; gaps=%v", layout, gaps)
		}
	}
}

func TestUsesTemplate(t *testing.T) {
	cases := []struct {
		layout PageLayout
		want   bool
	}{
		{PageLayout{}, false},
		{PageLayout{Template: "x"}, true},
		{PageLayout{Describe: "x"}, true},
		{PageLayout{Template: "   "}, false},
		{PageLayout{Describe: "\t\n"}, false},
		{PageLayout{Template: "  ", Describe: "  "}, false},
		{PageLayout{Bind: map[string]string{"a": "b"}}, false},
	}
	for i, c := range cases {
		if got := c.layout.UsesTemplate(); got != c.want {
			t.Errorf("case %d: UsesTemplate() = %v, want %v (%+v)", i, got, c.want, c.layout)
		}
	}
}

// A Bind with no template is meaningless. It must not silently do nothing that
// looks like it did something — the page is a plain one and should generate.
func TestBindWithoutTemplateIsHarmless(t *testing.T) {
	res, _, err := onePage(PageLayout{
		Name: "P",
		Bind: map[string]string{"items": "Thing"},
		Root: Block{Primitive: "page", Children: []Block{{Primitive: "table", Entity: "Thing"}}},
	}, &stubLibrary{ok: true})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(res.Pages[0].Source), "NewTree(") {
		t.Errorf("a plain page with a stray Bind did not generate:\n%s", res.Pages[0].Source)
	}
}

// The chart composite must not regress to gapping now that a Chart exists: the
// old message told a model to build a widget that was already there.
func TestChartDoesNotClaimTheWidgetIsMissing(t *testing.T) {
	_, gaps, src := resolveAndEmit(t, PageSpec{
		Entities: []EntitySpec{{Kind: EntitySeries, Name: "Reading", Fields: []FieldSpec{
			{Name: "time", SQLType: "timestamptz"},
			{Name: "value", SQLType: "numeric(12,2)"},
		}}},
		Pages: []PageLayout{{Name: "R", Root: Block{Primitive: "page", Children: []Block{
			{Primitive: "chart", Entity: "Reading"},
		}}}},
	})
	for _, g := range gaps {
		if strings.Contains(g.Context, "add a chart widget") {
			t.Errorf("stale gap text tells a model to build an existing widget: %v", g)
		}
	}
	if !strings.Contains(src, "NewChart(") {
		t.Errorf("chart did not resolve to the Chart widget:\n%s", src)
	}
}

// Every alias a design model might reach for has to land on the chart too, or
// the vocabulary is a trap: the alias resolves to the catalog widget by a
// different path with different binding.
func TestChartAliasesAllResolveTheSameWay(t *testing.T) {
	var reference string
	for _, name := range []string{"chart", "Chart", "chartblock", "graphblock"} {
		_, _, src := resolveAndEmit(t, PageSpec{
			Entities: []EntitySpec{{Kind: EntitySeries, Name: "Reading", Fields: []FieldSpec{
				{Name: "time", SQLType: "timestamptz"},
				{Name: "value", SQLType: "numeric(12,2)"},
			}}},
			Pages: []PageLayout{{Name: "R", Root: Block{Primitive: "page", Children: []Block{
				{Primitive: name, Entity: "Reading"},
			}}}},
		})
		if !strings.Contains(src, "NewChart(") {
			t.Errorf("primitive %q did not resolve to a Chart:\n%s", name, src)
			continue
		}
		if reference == "" {
			reference = src
			continue
		}
		if src != reference {
			t.Errorf("primitive %q produced different output from the canonical spelling", name)
		}
	}
}

// A form's action row is configurable now. The default must be unchanged, an
// explicit list must be honoured, and an empty list must drop the row — that
// last one is what lets a page of several groups over one record have one Save.
func TestFormActionRow(t *testing.T) {
	entity := EntitySpec{Kind: EntityTable, Name: "Thing", Fields: []FieldSpec{
		{Name: "id", SQLType: "uuid", PK: true}, {Name: "label", SQLType: "text"},
	}}
	build := func(props map[string]any) string {
		_, _, src := resolveAndEmit(t, PageSpec{
			Entities: []EntitySpec{entity},
			Pages: []PageLayout{{Name: "F", Root: Block{Primitive: "page", Children: []Block{
				{Primitive: "form", Entity: "Thing", Props: props},
			}}}},
		})
		return src
	}

	if src := build(nil); !strings.Contains(src, `"Save"`) || !strings.Contains(src, `"Cancel"`) {
		t.Errorf("the default action row is missing:\n%s", src)
	}
	if src := build(map[string]any{"actions": []string{"Submit"}}); !strings.Contains(src, `"Submit"`) {
		t.Errorf("a named action was not honoured:\n%s", src)
	}
	for _, empty := range []any{[]string{}, []any{}} {
		src := build(map[string]any{"actions": empty})
		if strings.Contains(src, `"Save"`) {
			t.Errorf("an empty action list (%T) did not drop the row:\n%s", empty, src)
		}
	}
	// A nil value is not the same as an empty list: it says nothing, so the
	// default stands.
	if src := build(map[string]any{"actions": nil}); !strings.Contains(src, `"Save"`) {
		t.Errorf("a nil actions value dropped the default row:\n%s", src)
	}
}

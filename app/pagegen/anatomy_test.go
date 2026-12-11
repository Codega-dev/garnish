package pagegen

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// A search-panel-shaped page exercising every panel-kit part through the
// translator: lede, prose, flow-strip, stat-strip, table, chart and
// callout arrive with real brief copy, bound rows reference a dataset,
// and one command gaps (wires are hand-bound).
const panelAnatomyJSON = `{
  "version": 1,
  "kind": "page",
  "rows": [
    {
      "n": 1,
      "id": "page",
      "widget": "Container",
      "content": "none",
      "parent": "",
      "board": "About",
      "layout": {
        "dir": "vertical",
        "gap": 2
      }
    },
    {
      "n": 2,
      "id": "lede",
      "widget": "inputs.Label",
      "content": "static",
      "parent": "page",
      "part": "lede",
      "text": "Full-text and semantic search over everything the server stores.",
      "board": "About"
    },
    {
      "n": 3,
      "id": "prose",
      "widget": "inputs.Label",
      "content": "static",
      "parent": "page",
      "part": "prose",
      "text": "A query runs twice and the two runs are fused.",
      "board": "About"
    },
    {
      "n": 4,
      "id": "pipe",
      "widget": "Container",
      "content": "none",
      "parent": "page",
      "part": "flow-strip",
      "layout": {
        "dir": "horizontal",
        "gap": 2
      },
      "board": "About"
    },
    {
      "n": 5,
      "id": "ingest",
      "widget": "inputs.Label",
      "content": "static",
      "parent": "pipe",
      "text": "Ingest",
      "board": "About"
    },
    {
      "n": 6,
      "id": "chunk",
      "widget": "inputs.Label",
      "content": "static",
      "parent": "pipe",
      "text": "Chunk",
      "board": "About"
    },
    {
      "n": 7,
      "id": "index",
      "widget": "Container",
      "content": "none",
      "parent": "page",
      "part": "stat-strip",
      "layout": {
        "dir": "horizontal",
        "gap": 2
      },
      "props": {
        "stats": [
          {"value": "48,210", "caption": "DOCUMENTS"},
          {"value": "612,540", "caption": "VECTORS"},
          {"value": "126 MB", "caption": "INDEX ON DISK"},
          {"value": "4 min", "caption": "LAST SYNC"}
        ]
      },
      "board": "About"
    },
    {
      "n": 8,
      "id": "handlers",
      "widget": "inputs.Tree",
      "variant": "Table",
      "content": "bound",
      "parent": "page",
      "part": "table",
      "source": "handlers.name",
      "columns": [
        "Name",
        "What"
      ],
      "board": "About"
    },
    {
      "n": 9,
      "id": "latency",
      "widget": "charts.Chart",
      "variant": "TimeSeries",
      "content": "bound",
      "parent": "page",
      "part": "chart",
      "source": "latency.p95",
      "board": "About"
    },
    {
      "n": 10,
      "id": "leak",
      "widget": "inputs.Alert",
      "variant": "Warning",
      "content": "static",
      "parent": "page",
      "part": "callout",
      "title": "Why this plugin looks like it leaks",
      "body": "Most of the resident set is the allocator arena.",
      "board": "About"
    },
    {
      "n": 11,
      "id": "restart",
      "widget": "inputs.Button",
      "content": "static",
      "parent": "page",
      "text": "Restart",
      "variant": "Outlined",
      "command": "click -> restart(id)",
      "board": "About"
    },
    {
      "n": 12,
      "id": "model",
      "widget": "inputs.ComboBox",
      "content": "static",
      "parent": "page",
      "label": "Embed model",
      "options": [
        "jina",
        "mini"
      ],
      "board": "About"
    }
  ],
  "datasets": [
    {
      "name": "handlers",
      "from": "plugin handlers",
      "cardinality": "list",
      "fields": [
        {
          "name": "name",
          "type": "text"
        },
        {
          "name": "what",
          "type": "text"
        }
      ]
    },
    {
      "name": "latency",
      "from": "query latency series",
      "cardinality": "list",
      "fields": [
        {
          "name": "at",
          "type": "timestamp"
        },
        {
          "name": "p95",
          "type": "number"
        }
      ]
    }
  ]
}`

func TestTranslateAnatomyPanel(t *testing.T) {
	doc, err := ParseAnatomyDoc([]byte(panelAnatomyJSON))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	spec, gaps, err := TranslateAnatomy(doc, "Search")
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	// Only the command gaps: everything else is buildable.
	if len(gaps) != 1 || gaps[0].Kind != GapDropped {
		t.Fatalf("gaps = %v, want exactly the command gap", gaps)
	}
	if len(spec.Pages) != 1 {
		t.Fatalf("pages = %d, want 1", len(spec.Pages))
	}
	if len(spec.Entities) != 2 {
		t.Fatalf("entities = %d, want handlers + latency", len(spec.Entities))
	}
	page, gaps2, src := resolveAndEmit(t, PageSpec{
		Name:     spec.Name,
		Entities: spec.Entities,
		Pages:    spec.Pages,
	})
	_ = page
	for _, g := range gaps2 {
		t.Logf("emit gap: %v", g)
	}
	for _, want := range []string{
		"Full-text and semantic search",
		"A query runs twice",
		`"Ingest"`,
		`"Chunk"`,
		`"→"`,
		`"48,210"`,
		`"DOCUMENTS"`,
		"Why this plugin looks like it leaks",
		"Most of the resident set",
		`inputs.NewTree(`,
		`inputs.TreeColumn{Title: "Name"`,
		`charts.NewChart(`,
		`inputs.NewNotificationList(`, // the callout: Alert is retired
		`.SetSeverity(inputs.NoticeWarning)`,
		`inputs.NewButton(`,
		`"Restart"`,
		`inputs.NewComboBox(`,
		`"Embed model"`,
		`"jina"`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q", want)
		}
	}
	if t.Failed() {
		t.Logf("emitted:\n%s", src)
	}
}

func TestParseAnatomyVersion(t *testing.T) {
	if _, err := ParseAnatomyDoc([]byte(`{"kind":"page","rows":[]}`)); err == nil {
		t.Error("missing version accepted")
	}
	if _, err := ParseAnatomyDoc([]byte(`{"version":2,"kind":"page","rows":[]}`)); err == nil {
		t.Error("version 2 accepted by a version 1 reader")
	}
	if _, err := ParseAnatomyDoc([]byte(`not json`)); err == nil {
		t.Error("non-JSON accepted")
	}
}

func TestTranslateAnatomyParents(t *testing.T) {
	doc, err := ParseAnatomyDoc([]byte(`{"version":1,"kind":"page","rows":[
		{"n":1,"id":"a","widget":"Container","content":"none","parent":"missing"},
		{"n":2,"id":"b","widget":"inputs.Label","content":"static","parent":"a","text":"Hi"}
	]}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	spec, gaps, err := TranslateAnatomy(doc, "P")
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if len(gaps) != 1 || gaps[0].Kind != GapUnresolvedRef {
		t.Errorf("gaps = %v, want the dangling-parent gap", gaps)
	}
	if len(spec.Pages) != 1 || len(spec.Pages[0].Root.Children) != 1 {
		t.Errorf("orphan was not attached to the root: %+v", spec.Pages)
	}
}

func TestTranslateAnatomyCycle(t *testing.T) {
	doc, err := ParseAnatomyDoc([]byte(`{"version":1,"kind":"page","rows":[
		{"n":1,"id":"a","widget":"Container","content":"none","parent":"b"},
		{"n":2,"id":"b","widget":"Container","content":"none","parent":"a"}
	]}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, _, err := TranslateAnatomy(doc, "P"); err == nil {
		t.Error("parent cycle accepted")
	}
}

func TestTranslateAnatomyColumnMismatch(t *testing.T) {
	// The design's column titles are the table's headers, exactly as drawn.
	// Titles that match no entity field leave the table unbound — nothing
	// from the entity renames or adds to them — and each stray title gaps
	// where the entity's kind is known (when the page resolves).
	doc, err := ParseAnatomyDoc([]byte(`{"version":1,"kind":"page","rows":[
		{"n":0,"id":"root","widget":"Container","content":"none","parent":""},
		{"n":1,"id":"t","widget":"inputs.Tree","variant":"Table","content":"bound",
		 "parent":"root","source":"things.name","columns":["Fancy","Titles"]}
	],"datasets":[{"name":"things","fields":[{"name":"name","type":"text"}]}]}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	spec, gaps, err := TranslateAnatomy(doc, "P")
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if len(gaps) != 0 {
		t.Errorf("translate gaps = %v, want none: matching titles to fields waits for the entity's kind", gaps)
	}
	res, gaps, err := Generate(spec, Options{Package: "pages"})
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	stray := 0
	for _, g := range gaps {
		if g.Kind == GapDropped && strings.Contains(g.Context, "matches no field of entity") {
			stray++
		}
	}
	if stray != 2 {
		t.Errorf("stray-title gaps = %d, want one per title: %v", stray, gaps)
	}
	src := string(res.Pages[0].Source)
	for _, want := range []string{`inputs.TreeColumn{Title: "Fancy", Resizable: true}`, `inputs.TreeColumn{Title: "Titles", Resizable: true}`} {
		if !strings.Contains(src, want) {
			t.Errorf("the design's headers were not emitted (%s):\n%s", want, src)
		}
	}
	if strings.Contains(src, `Title: "Name"`) || strings.Contains(src, "models.Dataset") {
		t.Errorf("the entity added to or bound a table whose titles name no field:\n%s", src)
	}
}

func TestTranslateAnatomyKinds(t *testing.T) {
	card, err := ParseAnatomyDoc([]byte(`{"version":1,"kind":"card","rows":[
		{"n":1,"id":"c","widget":"Container","content":"none","parent":""}
	]}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	spec, _, err := TranslateAnatomy(card, "Card")
	if err != nil {
		t.Fatalf("card translate: %v", err)
	}
	if len(spec.Pages) != 1 {
		t.Errorf("card kind built %d pages, want 1 preview", len(spec.Pages))
	}

	widget, err := ParseAnatomyDoc([]byte(`{"version":1,"kind":"widget","rows":[
		{"n":1,"id":"w","widget":"Container","content":"none","parent":""}
	]}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, gaps, err := TranslateAnatomy(widget, "W"); err != nil || len(gaps) == 0 {
		t.Errorf("widget kind must gap, got err=%v gaps=%v", err, gaps)
	}

	bogus, err := ParseAnatomyDoc([]byte(`{"version":1,"kind":"mural","rows":[]}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if _, _, err := TranslateAnatomy(bogus, "M"); err == nil {
		t.Error("unknown kind accepted")
	}
}

func TestTranslateAnatomyFieldTypes(t *testing.T) {
	doc, err := ParseAnatomyDoc([]byte(`{"version":1,"kind":"page","rows":[
		{"n":1,"id":"root","widget":"Container","content":"none","parent":""}
	],
		"datasets":[{"name":"d","fields":[
			{"name":"a","type":"text"},{"name":"b","type":"integer"},
			{"name":"c","type":"timestamp"},{"name":"e","type":"enum(x,y)"},
			{"name":"q","type":"hyperwave"}]}]}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	spec, gaps, err := TranslateAnatomy(doc, "P")
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	if len(gaps) != 1 || gaps[0].Kind != GapUnknownType {
		t.Errorf("gaps = %v, want the hyperwave gap", gaps)
	}
	var got []string
	for _, f := range spec.Entities[0].Fields {
		got = append(got, f.Name+"="+f.SQLType)
	}
	want := "a=text b=integer c=timestamptz e=enum(x,y) q=text"
	if strings.Join(got, " ") != want {
		t.Errorf("fields = %v, want %q", got, want)
	}
}

// An anatomy row's helper is the field's supporting text: it lands on
// HelperText rather than gapping as a field named "helper".
func TestTranslateAnatomyHelperIsHelperText(t *testing.T) {
	doc, err := ParseAnatomyDoc([]byte(`{"version":1,"kind":"page","rows":[
		{"n":1,"id":"root","widget":"Container","content":"none","parent":""},
		{"n":2,"id":"name-field","widget":"inputs.TextInput","content":"static","parent":"root",
		 "label":"Name","placeholder":"run name","helper":"Shown on the GPU queue"}
	]}`))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	spec, _, err := TranslateAnatomy(doc, "P")
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	_, gaps, src := resolveAndEmit(t, spec)
	for _, g := range gaps {
		if strings.Contains(strings.ToLower(g.String()), "helper") {
			t.Errorf("helper gapped: %v", g)
		}
	}
	if !strings.Contains(src, `SetHelperText("Shown on the GPU queue")`) {
		t.Errorf("emitted page lacks the helper text:\n%s", src)
	}
}

// The editor-docs-redesign round's toolbar and chrome rows, verbatim. The
// built page once had a filled Container where format-toolbar should be and
// lost every field the rows name; the translator must carry the variant,
// the parsed fields and the row id through to the emitted construction.
const editorToolbarAnatomyJSON = `{
  "version": 1,
  "kind": "page",
  "rows": [
    {"n": 1, "id": "page", "widget": "inputs.Container", "variant": "Plain", "content": "none", "board": "Anatomy.dc.html", "layout": {"dir": "vertical", "gap": 0}},
    {"n": 2, "id": "chrome-bar", "widget": "inputs.Container", "variant": "Filled", "fields": "height 56", "content": "none", "board": "Anatomy.dc.html", "parent": "page", "layout": {"dir": "horizontal", "gap": 3}},
    {"n": 3, "id": "back-button", "widget": "inputs.Button", "variant": "Icon", "fields": "icon arrow-left, tooltip Back, Soft", "content": "static", "board": "Anatomy.dc.html", "text": "Back", "parent": "chrome-bar"},
    {"n": 4, "id": "doc-title", "widget": "inputs.Label", "fields": "Title style", "content": "static", "board": "Anatomy.dc.html", "text": "Untitled document", "parent": "chrome-bar"},
    {"n": 8, "id": "format-toolbar", "widget": "inputs.ButtonGroup", "variant": "Toolbar", "fields": "elevated, Soft, 48px, full width; single row, CollapseToMenu: tools collapse right-to-left into overflow-menu, never wraps", "content": "none", "board": "Anatomy.dc.html", "parent": "page", "layout": {"dir": "horizontal", "gap": 0}},
    {"n": 9, "id": "history-group", "widget": "inputs.ButtonGroup", "variant": "Text", "fields": "icon buttons Undo, Redo, Print, Spellcheck, Paint format", "content": "static", "board": "Anatomy.dc.html", "options": ["Undo", "Redo", "Print", "Spellcheck", "Paint format"], "parent": "format-toolbar"},
    {"n": 10, "id": "zoom-select", "widget": "inputs.ComboBox", "variant": "Bare", "fields": "value 100%; GAP: no zoom widget, ComboBox stands in", "content": "static", "board": "Anatomy.dc.html", "options": ["50%", "75%", "100%", "125%", "150%", "200%"], "parent": "format-toolbar"},
    {"n": 26, "id": "toolbar-divider", "widget": "inputs.Separator", "variant": "Middle", "fields": "vertical", "content": "none", "board": "Anatomy.dc.html", "parent": "format-toolbar"}
  ]
}`

func TestTranslateAnatomyEditorToolbar(t *testing.T) {
	doc, err := ParseAnatomyDoc([]byte(editorToolbarAnatomyJSON))
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	spec, gaps, err := TranslateAnatomy(doc, "files-editor")
	if err != nil {
		t.Fatalf("translate: %v", err)
	}
	root := spec.Pages[0].Root
	var toolbar *Block
	for i := range root.Children {
		if root.Children[i].Props["id"] == "format-toolbar" {
			toolbar = &root.Children[i]
		}
	}
	if toolbar == nil {
		t.Fatalf("no format-toolbar block under the page root: %+v", root.Children)
	}
	if toolbar.Primitive != "ButtonGroup" || toolbar.Props["Variant"] != "Toolbar" {
		t.Fatalf("format-toolbar = %s variant %v, want ButtonGroup variant Toolbar", toolbar.Primitive, toolbar.Props["Variant"])
	}
	for k, want := range map[string]any{"CollapseToMenu": true, "Elevation": 1, "Shape": "Soft", FieldFixedH: 48, FieldStretch: "horizontal", "Vertical": false} {
		if got := toolbar.Props[k]; got != want {
			t.Errorf("format-toolbar %s = %v, want %v", k, got, want)
		}
	}

	gapText := ""
	for _, g := range gaps {
		gapText += g.String() + "\n"
	}
	for _, want := range []string{
		`row "format-toolbar" field "never wraps"`,
		`row "zoom-select" field "GAP: no zoom widget"`,
		`row "toolbar-divider" field "vertical"`,
	} {
		if !strings.Contains(gapText, want) {
			t.Errorf("gaps missing %q:\n%s", want, gapText)
		}
	}
	// chrome-bar's only field is its height, which the scaffold keeps: there
	// is nothing left to hand to a person, so no "resolves to the section
	// scaffold" gap.
	if strings.Contains(gapText, `row "chrome-bar"`) {
		t.Errorf("the scaffold kept chrome-bar's height, yet it gapped:\n%s", gapText)
	}

	// Built as design_build builds it: the row ids are the widget ids.
	res, genGaps, err := Generate(spec, Options{Package: "pages"})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	src := string(res.Pages[0].Source)
	for _, want := range []string{
		`inputs.NewButtonGroup("format-toolbar"`,
		`format_toolbar.CollapseToMenu = true`,
		`format_toolbar.SetStretch(1, 0)`,
		`inputs.NewContainer("chrome-bar"`,
		`catalog.ApplyVariant(chrome_bar, "Container", "Filled")`,
		`chrome_bar.SetFixedSize(0, 56)`,
		`back_button.SetIconName("arrow-left")`,
		`doc_title.Typography = theme.UITextStyleTitle`,
		`zoom_select.SetValue("100%")`,
		`filesEditor.AddChild(page)`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q", want)
		}
	}
	if strings.Contains(src, `inputs.NewContainer("format-toolbar"`) {
		t.Errorf("format-toolbar fell back to a Container")
	}
	// The ButtonGroup "Toolbar" variant was removed (a group renders only
	// Button children; mixed bars are inputs.Toolbar): the row still
	// names it, so the resolver keeps the plain group and reports the
	// unknown variant instead of styling it. A design that means a
	// toolbar names widget inputs.Toolbar and rides the toolbar
	// composite instead.
	if strings.Contains(src, `"ButtonGroup", "Toolbar"`) {
		t.Errorf("format-toolbar still applies the removed Toolbar variant:\n%s", src)
	}
	foundVariantGap := false
	for _, g := range genGaps {
		if strings.Contains(g.String(), `has no variant "Toolbar"`) {
			foundVariantGap = true
		}
	}
	if !foundVariantGap {
		t.Errorf("no unknown-variant gap for the retired Toolbar variant; gaps = %v", genGaps)
	}
	if strings.Contains(src, "files-editor-") {
		t.Errorf("an id carries the page's name:\n%s", src)
	}
	if t.Failed() {
		t.Logf("emitted:\n%s", src)
	}
}

// emitDesign builds a translated spec the way design_build does — Generate,
// not the resolver alone — and returns the first page's source.

// anatomyFixture reads a real design round's anatomy.json, copied under
// testdata/ so the tests do not depend on a checkout beside this one.
func anatomyFixture(t *testing.T, name string) *AnatomyDoc {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	doc, err := ParseAnatomyDoc(raw)
	if err != nil {
		t.Fatalf("parse %s: %v", name, err)
	}
	return doc
}

// designBuild runs what design_build runs before the model-free rungs end:
// translate, lay the caller's catalog over the spec, generate. The gaps are
// every rung's, in the order the tool reports them.
func designBuild(t *testing.T, doc *AnatomyDoc, page string, extra []BindingSource) (*Result, PageSpec, []Gap) {
	t.Helper()
	spec, gaps, err := TranslateAnatomy(doc, page)
	if err != nil {
		t.Fatalf("TranslateAnatomy: %v", err)
	}
	spec, cgaps := ApplyCatalog(spec, extra)
	_, bgaps := ProposeBindings(spec, extra)
	res, ggaps, err := Generate(spec, Options{Package: "pages"})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	gaps = append(append(append(gaps, cgaps...), bgaps...), ggaps...)
	return res, spec, gaps
}

func pageFile(t *testing.T, res *Result, file string) string {
	t.Helper()
	for _, p := range res.Pages {
		if p.Page.FileName == file {
			return string(p.Source)
		}
	}
	t.Fatalf("no page %q among %d", file, len(res.Pages))
	return ""
}

// The gpu-queue round, built from its real anatomy. Every defect the first
// build of it needed hand repair for is pinned here against the anatomy it
// was given: ids, root, variants, size, ratio, columns.
func TestBuildGPUQueueAnatomyKeepsTheDesign(t *testing.T) {
	doc := anatomyFixture(t, "gpu_queue_anatomy.json")
	if len(doc.Rows) != 26 {
		t.Fatalf("fixture has %d rows, want the 26 the round drew", len(doc.Rows))
	}
	res, _, _ := designBuild(t, doc, "gpu-queue", nil)
	if len(res.Pages) != 1 {
		t.Fatalf("pages = %d, want 1 (no row names a card)", len(res.Pages))
	}
	src := pageFile(t, res, "gpu_queue.glimmer.go")

	// Every row id is a construction id, verbatim.
	for _, r := range doc.Rows {
		if !strings.Contains(src, `("`+r.ID+`"`) {
			t.Errorf("row %q is not constructed under its own id", r.ID)
		}
	}
	if strings.Contains(src, "gpu-queue-gpu-") {
		t.Errorf("an id still carries the page name:\n%s", src)
	}

	for _, want := range []string{
		// The root row is a widget, held by the receiver as its one child.
		`gpu_page := inputs.NewContainer("gpu-page")`,
		`gpuQueue.AddChild(gpu_page)`,
		// Variants, on the scaffold as on every other widget.
		`catalog.ApplyVariant(gpu_page, "Container", "Plain")`,
		`catalog.ApplyVariant(gpu_charts, "Container", "Outlined")`,
		`catalog.ApplyVariant(gpu_rule_form, "Container", "Outlined")`,
		// The charts strip is 160 high, as a literal.
		`gpu_charts.SetFixedSize(0, 160)`,
		// The split is 70/30, panes side by side, by constant name.
		`inputs.NewSplitter("gpu-split", inputs.SplitterVertical)`,
		`gpu_split.Ratio = 0.7`,
		// Columns: exactly the design's, nothing from the 29-field entity.
		`inputs.TreeColumn{Title: "Wait/Elapsed", Resizable: true}`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("emitted page missing %q", want)
		}
	}
	if strings.Contains(src, "SetFixedSize(0, theme") {
		t.Errorf("a fixed size was emitted as arithmetic, which the designer's round trip drops")
	}
	if strings.Contains(src, "NewSplitter(\"gpu-split\", 0)") {
		t.Errorf("the splitter's orientation is a bare 0")
	}
	if got := treeColumnTitles(src, "gpu_tree"); strings.Join(got, "|") != "Job|Kind|Tier|Skill|Wait/Elapsed|Fits" {
		t.Errorf("gpu-tree columns = %v, want the design's six", got)
	}
	if got := treeColumnTitles(src, "gpu_fits_table"); strings.Join(got, "|") != "Resource|Fits|Why" {
		t.Errorf("gpu-fits-table columns = %v, want the design's three", got)
	}
}

// treeColumnTitles lists the titles of the SetColumns call on a tree's variable.
func treeColumnTitles(src, v string) []string {
	for _, line := range strings.Split(src, "\n") {
		if !strings.HasPrefix(strings.TrimSpace(line), v+".SetColumns(") {
			continue
		}
		var out []string
		for _, m := range regexp.MustCompile(`Title: "([^"]*)"`).FindAllStringSubmatch(line, -1) {
			out = append(out, m[1])
		}
		return out
	}
	return nil
}

// The same anatomy, built twice, is byte-identical: ids, variants and the
// registered cards do not leak order or state between builds.
func TestBuildAnatomyIsDeterministic(t *testing.T) {
	build := func() string {
		doc := anatomyFixture(t, "gpu_queue_anatomy.json")
		for i := range doc.Rows {
			if doc.Rows[i].ID == "gpu-rule-form" {
				doc.Rows[i].Card = "gpu_rule_form"
			}
		}
		res, _, _ := designBuild(t, doc, "gpu-queue", nil)
		var sb strings.Builder
		for _, p := range res.Pages {
			sb.WriteString(p.Page.FileName + "\n" + string(p.Source))
		}
		return sb.String()
	}
	if a, b := build(), build(); a != b {
		t.Error("two builds of one anatomy differ")
	}
}

// A source that is an rpc reply is not a table: with the caller's catalog
// naming gpuQueue as one, the page gets no schema, no Dataset, no gqlsource
// and no column prefetch — only a record type and one typed setter per bound
// region — and the ledger cites each region as "rpc gpuQueue.<path>".
func TestBuildGPUQueueAsRPCBindsNoGraphQL(t *testing.T) {
	doc := anatomyFixture(t, "gpu_queue_anatomy.json")
	extra, err := ParseBindingCatalog([]byte(`[{"name":"gpuQueue","kind":"rpc","fields":[
		{"name":"resourceName","type":"text"},{"name":"pausedCount","type":"integer"}]}]`))
	if err != nil {
		t.Fatal(err)
	}
	res, spec, gaps := designBuild(t, doc, "gpu-queue", extra)
	src := pageFile(t, res, "gpu_queue.glimmer.go")

	for _, banned := range []string{"models.Dataset", "gqlsource", "ColumnOption", "ops.TableQuery", "databinding", "bindData"} {
		if strings.Contains(src, banned) {
			t.Errorf("a push source reached the GraphQL layer (%s):\n%s", banned, src)
		}
	}
	if strings.TrimSpace(res.Schema.DSL) != "" && strings.Contains(res.Schema.DSL, "GpuQueue") {
		t.Errorf("the rpc reply became a table:\n%s", res.Schema.DSL)
	}

	// One setter per bound region, and nothing else.
	var bound []string
	for _, r := range doc.Rows {
		if strings.EqualFold(r.Content, "bound") && strings.HasPrefix(r.Source, "gpuQueue.") {
			bound = append(bound, r.ID)
		}
	}
	setters := regexp.MustCompile(`(?m)^func \(gpuQueue \*GpuQueue\) (Set\w+)\(`).FindAllStringSubmatch(src, -1)
	if len(setters) != len(bound) {
		t.Fatalf("%d setters for %d bound regions %v:\n%s", len(setters), len(bound), bound, src)
	}
	for _, id := range bound {
		if !strings.Contains(src, "func (gpuQueue *GpuQueue) "+setterName(id)+"(") {
			t.Errorf("no setter for bound region %q", id)
		}
	}
	for _, want := range []string{
		"type GpuQueueGpuQueueRecord struct",
		"func (gpuQueue *GpuQueue) SetGpuTree(v []GpuQueueGpuQueueRecord)",
		"func (gpuQueue *GpuQueue) SetGpuPausedChip(v GpuQueueGpuQueueRecord)",
		`core.FindByID(gpuQueue, "gpu-tree").(*inputs.Tree)`,
		// The paused chip cites one integer field: its body is generated.
		"w.SetText(strconv.Itoa(v.PausedCount))",
		`"github.com/ricochet2200/glimmer/core"`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("push scope missing %q", want)
		}
	}
	// The record carries the dataset's fields typed from their SQL types
	// (gofmt aligns the columns, so the spacing is not part of the claim).
	for field, goType := range map[string]string{"ResourceName": "string", "MemUsedMb": "int", "Utilization": "float64", "FitsYes": "bool", "SampleTime": "string"} {
		if !regexp.MustCompile(`\n\t` + field + `\s+` + goType + `\n`).MatchString(src) {
			t.Errorf("record field %s %s missing", field, goType)
		}
	}

	bindings, _ := ProposeBindings(spec, extra)
	rpcCites := 0
	for _, b := range bindings {
		if strings.HasPrefix(b.Source, "rpc gpuQueue.") {
			rpcCites++
		}
		if !strings.HasPrefix(b.Source, "rpc ") {
			t.Errorf("binding %+v is not recorded as an rpc cite", b)
		}
	}
	if rpcCites == 0 {
		t.Error("no region was recorded as an rpc cite")
	}
	ledger := FormatBindingLedger("gpu-queue", bindings, nil)
	if !strings.Contains(ledger, `bind "rows" to rpc gpuQueue.queued.label`) ||
		!strings.Contains(ledger, `bind "text" to rpc gpuQueue.pausedCount`) {
		t.Errorf("ledger does not record the rpc cites:\n%s", ledger)
	}

	// The two descriptions of gpuQueue disagree about its kind; the report says so.
	var disagreed bool
	for _, g := range gaps {
		if g.Where == "catalog gpuQueue" && strings.Contains(g.Context, "kind table vs rpc") {
			disagreed = true
		}
	}
	if !disagreed {
		t.Errorf("the catalog/anatomy disagreement was not reported: %v", gaps)
	}
}

// The catalog wins a name clash, and the anatomy's fields are merged in: the
// result keeps every field the design listed, with the catalog's kind and the
// catalog's types where both name a field.
func TestApplyCatalogCatalogWinsClash(t *testing.T) {
	doc := anatomyFixture(t, "gpu_queue_anatomy.json")
	spec, _, err := TranslateAnatomy(doc, "gpu-queue")
	if err != nil {
		t.Fatal(err)
	}
	extra := []BindingSource{{Name: "GpuQueue", Kind: "rpc", Fields: []FieldSpec{{Name: "pausedCount", SQLType: "text"}}}}
	merged, gaps := ApplyCatalog(spec, extra)
	if len(merged.Entities) != 1 || merged.Entities[0].Kind != EntityRPC {
		t.Fatalf("entities = %+v, want gpuQueue as an rpc source", merged.Entities)
	}
	if spec.Entities[0].Kind != EntityTable {
		t.Error("ApplyCatalog changed the spec it was given")
	}
	e := merged.Entities[0]
	if e.Name != "GpuQueue" {
		t.Errorf("name = %q, want the catalog's spelling", e.Name)
	}
	if len(e.Fields) != len(spec.Entities[0].Fields) {
		t.Errorf("fields = %d, want the anatomy's %d merged in", len(e.Fields), len(spec.Entities[0].Fields))
	}
	if e.Fields[0].Name != "pausedCount" || e.Fields[0].SQLType != "text" {
		t.Errorf("the catalog's field and type did not lead: %+v", e.Fields[0])
	}
	if len(gaps) != 1 || !strings.Contains(gaps[0].Context, "kind table vs rpc") || !strings.Contains(gaps[0].Context, "field pausedCount: type integer vs text") {
		t.Errorf("gaps = %v, want one report of the kind and the type disagreement", gaps)
	}

	// Agreement is silent.
	agree := []BindingSource{{Name: "gpuQueue", Kind: "table", Fields: []FieldSpec{{Name: "pausedCount", SQLType: "integer"}}}}
	if _, gaps := ApplyCatalog(spec, agree); len(gaps) != 0 {
		t.Errorf("a catalog that agrees reported %v", gaps)
	}
}

// A catalog-only push source is added so a region can cite it; a catalog-only
// table or ticket is not, because it exists already and the build must not
// create it.
func TestApplyCatalogAddsOnlyPushSources(t *testing.T) {
	spec := PageSpec{Entities: []EntitySpec{{Kind: EntityTable, Name: "own", Fields: []FieldSpec{{Name: "a", SQLType: "text"}}}}}
	extra := []BindingSource{
		{Name: "feed", Kind: "rpc", Fields: []FieldSpec{{Name: "n", SQLType: "integer"}}},
		{Name: "tickets", Kind: "ticket"},
		{Name: "odd", Kind: "wormhole"},
	}
	merged, gaps := ApplyCatalog(spec, extra)
	var names []string
	for _, e := range merged.Entities {
		names = append(names, e.Name+":"+string(e.Kind))
	}
	if strings.Join(names, " ") != "own:table feed:rpc" {
		t.Errorf("entities = %v", names)
	}
	if len(gaps) != 1 || gaps[0].Kind != GapUnknownKind {
		t.Errorf("gaps = %v, want the unknown kind", gaps)
	}
}

// The training console's sources: sftTrainings named a ticket by the caller
// still binds as it did — a cited ticket, never an rpc push — and the
// schema now says it is a ticket kind, not a table the build would create.
func TestBuildTrainingConsoleTicketCatalog(t *testing.T) {
	doc := anatomyFixture(t, "training_console_anatomy.json")
	extra, err := ParseBindingCatalog([]byte(`[{"name":"sftTrainings","kind":"ticket","fields":[
		{"name":"trainMixGap","type":"number"},{"name":"state","type":"text"}]}]`))
	if err != nil {
		t.Fatal(err)
	}
	res, spec, _ := designBuild(t, doc, "training-console", extra)
	if !strings.Contains(res.Schema.DSL, "ticket SftTrainings {") {
		t.Errorf("sftTrainings is not a ticket block:\n%s", res.Schema.DSL)
	}
	bindings, _ := ProposeBindings(spec, extra)
	cited := 0
	for _, b := range bindings {
		if strings.Contains(b.Source, "sftTrainings") {
			cited++
			if strings.HasPrefix(b.Source, "rpc ") {
				t.Errorf("a ticket was recorded as a push source: %+v", b)
			}
		}
	}
	if cited == 0 {
		t.Error("no region cites sftTrainings")
	}
	for _, p := range res.Pages {
		if strings.Contains(string(p.Source), "Push scope") {
			t.Errorf("%s grew push setters though every source is a table or ticket", p.Page.FileName)
		}
	}
}

// The training console's thirteen stage panes build as thirteen card files
// and the page's Stepper adds each one, where the first build left them
// inline. The card names are written onto the rows here, as a design that
// names its cards would carry them.
func TestBuildTrainingConsoleSplitsStageCards(t *testing.T) {
	doc := anatomyFixture(t, "training_console_anatomy.json")
	var stages []string
	for i := range doc.Rows {
		id := doc.Rows[i].ID
		if strings.HasPrefix(id, "stage-") && id != "stage-tabs" {
			doc.Rows[i].Card = "training_" + strings.TrimPrefix(id, "stage-")
			stages = append(stages, id)
		}
	}
	if len(stages) != 13 {
		t.Fatalf("fixture has %d stage rows, want 13", len(stages))
	}
	res, _, gaps := designBuild(t, doc, "training-console", nil)

	var cardFiles []string
	for _, p := range res.Pages {
		if strings.HasPrefix(p.Page.FileName, "cards/") {
			cardFiles = append(cardFiles, p.Page.FileName)
		}
	}
	if len(cardFiles) != 13 {
		t.Fatalf("card files = %v, want 13", cardFiles)
	}
	if len(res.Pages) != 2+13 {
		t.Errorf("pages = %d, want the console, the new-run dialog and 13 cards", len(res.Pages))
	}

	page := pageFile(t, res, "training_console_console.glimmer.go")
	if strings.Contains(page, "NewCard(") {
		t.Errorf("a stage pane stayed inline in the page:\n%s", page)
	}
	if n := strings.Count(page, "stage_tabs.AddStep("); n != 13 {
		t.Errorf("the stepper adds %d steps, want 13", n)
	}
	if !strings.Contains(page, `"example.com/garnish/cards"`) {
		t.Error("the page constructs cards but does not import them")
	}
	for _, id := range stages {
		stem := "training_" + strings.TrimPrefix(id, "stage-")
		ctor := "cards.NewTraining" + strings.ToUpper(strings.TrimPrefix(id, "stage-")[:1]) + strings.TrimPrefix(id, "stage-")[1:]
		if !strings.Contains(page, ctor+`("training-`+strings.TrimPrefix(id, "stage-")+`-card")`) {
			t.Errorf("the page does not construct %s", ctor)
		}

		card := pageFile(t, res, "cards/"+stem+".glimmer.go")
		if !strings.HasPrefix(card, "package cards\n") {
			t.Errorf("%s is not in package cards", stem)
		}
		// The card's own Build constructs the row that rooted it, under its
		// anatomy id, as the receiver's one child.
		if !strings.Contains(card, `inputs.NewCard("`+id+`")`) {
			t.Errorf("card %s does not construct its root row %q", stem, id)
		}
		if !strings.Contains(card, ".AddChild("+strings.ReplaceAll(id, "-", "_")+")") {
			t.Errorf("card %s does not hold %q as its child", stem, id)
		}
	}
	// A pane's rows moved with it, ids intact.
	spec := pageFile(t, res, "cards/training_spec.glimmer.go")
	for _, id := range []string{"spec-grid", "spec-note", "accept-spec", "withdraw-spec"} {
		if !strings.Contains(spec, `("`+id+`"`) {
			t.Errorf("training_spec lost row %q", id)
		}
		if strings.Contains(page, `("`+id+`"`) {
			t.Errorf("row %q is in the page as well as its card", id)
		}
	}
	for _, g := range gaps {
		if strings.Contains(g.Context, "would shadow") || strings.Contains(g.Context, "repeats an earlier card") || strings.Contains(g.Context, "names card") {
			t.Errorf("a card split needed a repair: %v", g)
		}
	}
}

// Cards are found the way the builder and the verifier both read them: an
// explicit key (typed or in props), a row on another board than its parent,
// nesting, and the repairs a name needs.
func TestAnatomyCards(t *testing.T) {
	doc, err := ParseAnatomyDoc([]byte(`{"version":1,"kind":"page","rows":[
		{"n":1,"id":"root","widget":"Container","content":"none","board":"A"},
		{"n":2,"id":"typed","widget":"Container","content":"none","parent":"root","board":"A","card":"typed_card"},
		{"n":3,"id":"inner","widget":"Label","content":"static","parent":"typed","board":"A"},
		{"n":4,"id":"nested","widget":"Container","content":"none","parent":"typed","board":"A","props":{"card":"nested_card"}},
		{"n":5,"id":"deep","widget":"Label","content":"static","parent":"nested","board":"A"},
		{"n":6,"id":"popup","widget":"Container","content":"none","parent":"root","board":"B"},
		{"n":7,"id":"popup-title","widget":"Label","content":"static","parent":"popup","board":"B"},
		{"n":8,"id":"clash","widget":"Container","content":"none","parent":"root","board":"A","card":"button"},
		{"n":9,"id":"again","widget":"Container","content":"none","parent":"root","board":"A","card":"typed-card"},
		{"n":10,"id":"orphan","widget":"Container","content":"none","board":"A","card":"nowhere_to_hang"}
	]}`))
	if err != nil {
		t.Fatal(err)
	}
	cards := doc.Cards()
	byRoot := map[string]AnatomyCard{}
	for _, c := range cards {
		byRoot[c.RootID] = c
	}
	if len(cards) != 5 {
		t.Fatalf("cards = %+v, want typed, nested, popup, clash, again", cards)
	}
	if c := byRoot["typed"]; c.Stem != "typed_card" || c.TypeName != "TypedCard" || strings.Join(c.Rows, " ") != "typed inner" {
		t.Errorf("typed = %+v: a nested card's rows belong to the nested card", c)
	}
	if c := byRoot["nested"]; c.Name != "nested_card" || strings.Join(c.Rows, " ") != "nested deep" {
		t.Errorf("nested = %+v: the key under props is read when the typed key is absent", c)
	}
	if c := byRoot["popup"]; c.Stem != "popup" || strings.Join(c.Rows, " ") != "popup popup-title" {
		t.Errorf("popup = %+v: a board change splits the subtree under the row's id", c)
	}
	if c := byRoot["clash"]; c.Stem != "button_card" || c.Note == "" {
		t.Errorf("clash = %+v: a card named like a catalog widget would be shadowed by it", c)
	}
	if c := byRoot["again"]; c.Stem != "typed_card_2" || c.Note == "" {
		t.Errorf("again = %+v: a repeated file name is numbered, with a note", c)
	}
	if _, ok := byRoot["orphan"]; ok {
		t.Error("a card key on a row with no parent split something")
	}

	spec, gaps, err := TranslateAnatomy(doc, "P")
	if err != nil {
		t.Fatal(err)
	}
	var cardLayouts []string
	for _, p := range spec.Pages {
		if p.Card {
			cardLayouts = append(cardLayouts, p.Name)
		}
	}
	if strings.Join(cardLayouts, " ") != "typed_card nested_card popup button_card typed_card_2" {
		t.Errorf("card layouts = %v", cardLayouts)
	}
	var orphan bool
	for _, g := range gaps {
		if strings.Contains(g.Context, `"orphan" names card "nowhere_to_hang" but has no parent`) {
			orphan = true
		}
	}
	if !orphan {
		t.Errorf("the card key with nothing to hang from was not reported: %v", gaps)
	}
}

// The dataset kinds a design names are read; one it does not know is a table
// with a gap, never a refusal.
func TestTranslateAnatomyDatasetKinds(t *testing.T) {
	doc, err := ParseAnatomyDoc([]byte(`{"version":1,"kind":"page","rows":[
		{"n":1,"id":"root","widget":"Container","content":"none"}],
		"datasets":[
		 {"name":"a","kind":"rpc","fields":[{"name":"x","type":"text"}]},
		 {"name":"b","kind":"ticket"},
		 {"name":"c","kind":"table"},
		 {"name":"d"},
		 {"name":"e","kind":"wormhole"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	spec, gaps, err := TranslateAnatomy(doc, "P")
	if err != nil {
		t.Fatal(err)
	}
	var kinds []string
	for _, e := range spec.Entities {
		kinds = append(kinds, e.Name+":"+string(e.Kind))
	}
	if strings.Join(kinds, " ") != "a:rpc b:ticket c:table d:table e:table" {
		t.Errorf("kinds = %v", kinds)
	}
	if len(gaps) != 1 || gaps[0].Kind != GapUnknownKind {
		t.Errorf("gaps = %v, want the unknown kind", gaps)
	}
}

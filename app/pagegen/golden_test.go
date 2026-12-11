package pagegen

import (
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/ops"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// goldenPath is the hand-written page this spec was reversed from. It is a real
// page of the designer — an alert, a toolbar, and a data-bound flat tree — so
// the fixture measures the generator against something a person actually built
// rather than against the generator's own habits.
const goldenPath = "../../pages/groups.glimmer.go"

// groupsSpec is pages/groups.glimmer.go written the way layer 1 would describe
// it: entity kinds and SQL types, layout primitives and hints, and not one
// glimmer type name that a design model would have to be taught.
func groupsSpec() PageSpec {
	return PageSpec{
		Name: "Groups admin",
		Entities: []EntitySpec{{
			Kind: EntityTable,
			Name: "Groups",
			Doc:  "A tenant group; groups nest to form the access tree.",
			Fields: []FieldSpec{
				{Name: "name", SQLType: "text", Doc: "Display name"},
				{Name: "path", SQLType: "text", Doc: "Materialised ancestor path"},
				{Name: "handle", SQLType: "text", Nullable: true, Doc: "Namespace of the group's tables"},
				{Name: "parent_id", SQLType: "uuid", Nullable: true, Ref: "Groups.id"},
			},
		}},
		Pages: []PageLayout{{
			Name: "Groups",
			Root: Block{Primitive: "Page", Children: []Block{
				{Primitive: "Alert", Props: map[string]any{"ShowCloseButton": true}},
				{Primitive: "Row", Children: []Block{
					{Primitive: "TextField", Props: map[string]any{"Label": "Parent group ID (optional)"}},
					{Primitive: "TextField", Props: map[string]any{"Label": "Name"}},
					{Primitive: "Button", Props: map[string]any{"Text": "Add", "IconName": "add", "Variant": "ButtonIcon"}},
					{Primitive: "Button", Props: map[string]any{"Text": "Refresh", "IconName": "refresh", "Variant": "ButtonIcon"}},
				}},
				{Primitive: "Table", Entity: "Groups", Fields: []string{"name", "path", "handle"}},
			}},
		}},
	}
}

// TestGenerate_GroupsGolden is the end-to-end thread: one PageSpec becomes a
// schema, a document, a set of bindings, a .glimmer.go file, and a rendered
// image — with no model anywhere — and the result is measured against the
// hand-written page it was reversed from.
func TestGenerate_GroupsGolden(t *testing.T) {
	result, gaps, err := Generate(groupsSpec(), Options{Package: "pages"})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if len(gaps) != 0 {
		t.Fatalf("unexpected gaps: %v", gaps)
	}
	if len(result.Pages) != 1 {
		t.Fatalf("pages = %d, want 1", len(result.Pages))
	}
	got := result.Pages[0]
	src := string(got.Source)

	// 1. The schema half: the DSL parses (Generate gates it) and describes the
	// table the page queries.
	if _, ok := result.Schema.Table("Groups"); !ok {
		t.Fatalf("generated schema has no Groups table:\n%s", result.Schema.DSL)
	}
	if !strings.Contains(result.Schema.DSL, "parent_id uuid") ||
		!strings.Contains(result.Schema.DSL, "->Groups.id") {
		t.Errorf("the self-reference did not survive:\n%s", result.Schema.DSL)
	}

	// 2. The layout half: the generated page carries the same widget vocabulary
	// as the hand-written one. Presence, not counts: the hand-written page
	// keeps growing product chrome the spec never described (Plan 64's
	// request-access button, exception-roles table and fold button, all
	// hidden until access state shows them), and a count would fail every
	// such addition without the generator having lost anything.
	want := widgetCounts(t, goldenPath)
	gotCounts := countTypes(got.Page.Document.Root)
	for _, typ := range []string{"NotificationList", "TextInput", "Button", "Tree"} {
		if want[typ] > 0 && gotCounts[typ] == 0 {
			t.Errorf("generated page has no %s, the hand-written page has %d\n%s",
				typ, want[typ], src)
		}
	}

	// 3. The binding half: the table queries the same field with the same
	// columns the hand-written page binds.
	if len(got.Page.Document.Datasets) != 1 {
		t.Fatalf("datasets = %d, want 1", len(got.Page.Document.Datasets))
	}
	ds := got.Page.Document.Datasets[0]
	q, ok := ds.Op.(ops.TableQuery)
	if !ok || q.Field != "groups" {
		t.Errorf("Op = %#v, want a TableQuery on groups", ds.Op)
	}
	if fields := columnFields(ds); strings.Join(fields, ",") != "name,path,handle" {
		t.Errorf("dataset columns = %v, want name,path,handle", fields)
	}
	goldenDS := goldenDataset(t, goldenPath)
	if goldenQ, ok := goldenDS.Op.(ops.TableQuery); ok && goldenQ.Field != q.Field {
		t.Errorf("query field = %q, the hand-written page uses %q", q.Field, goldenQ.Field)
	}
	if goldenFields := columnFields(goldenDS); strings.Join(goldenFields, ",") != strings.Join(columnFields(ds), ",") {
		t.Errorf("columns = %v, the hand-written page binds %v", columnFields(ds), goldenFields)
	}

	// 4. The file is a real page: it reads back and it renders. EmitPage
	// already proved both, so this only pins the identity the writer needs.
	if got.Page.FileName != "groups.glimmer.go" || got.Page.TypeName != "Groups" {
		t.Errorf("page identity = %q / %q, want groups.glimmer.go / Groups", got.Page.FileName, got.Page.TypeName)
	}
	if !strings.HasPrefix(src, "package pages") {
		t.Errorf("emitted file does not start with its package clause:\n%s", src)
	}
	if t.Failed() {
		t.Logf("generated %s:\n%s\n--- schema ---\n%s", got.Page.FileName, src, result.Schema.DSL)
	}
}

// TestGenerate_GroupsGoldenRenders keeps the render explicit: the sweep that
// follows layer 2 consumes pixels, and a page that resolves but renders empty
// would pass every structural check above.
func TestGenerate_GroupsGoldenRenders(t *testing.T) {
	// A theme has to be installed or every colour a widget derives resolves to
	// the zero value and the page renders blank — RenderDocument even fills its
	// background from Tokens.SurfaceDim. This used to pass without one
	// only because an unstyled Label fell through to render.NewDefaultStyle,
	// whose text is hardcoded white; that is a last-resort default, not the
	// theme, so the assertion below was measuring the wrong thing.
	prev := theme.Active()
	t.Cleanup(func() { theme.SetTheme(prev) })
	theme.SetTheme(themes.Light())

	result, _, err := Generate(groupsSpec(), Options{})
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	img, err := RenderPage(catalog.New(), result.Pages[0].Page)
	if err != nil {
		t.Fatalf("RenderPage: %v", err)
	}
	if b := img.Bounds(); b.Dx() != PreviewWidth || b.Dy() != PreviewHeight {
		t.Errorf("rendered %v, want %dx%d", b, PreviewWidth, PreviewHeight)
	}
	if uniform(img.Pix) {
		t.Error("the rendered page is a single flat colour — nothing was drawn")
	}
}

// widgetCounts reads the hand-written page and counts its widget types.
func widgetCounts(t *testing.T, path string) map[string]int {
	t.Helper()
	doc, err := goread.Parse(filepath.FromSlash(path), catalog.New())
	if err != nil {
		t.Fatalf("reading the golden page %s: %v", path, err)
	}
	return countTypes(doc.Root)
}

// goldenDataset reads the hand-written page's single dataset.
func goldenDataset(t *testing.T, path string) models.Dataset {
	t.Helper()
	doc, err := goread.Parse(filepath.FromSlash(path), catalog.New())
	if err != nil {
		t.Fatalf("reading the golden page %s: %v", path, err)
	}
	if len(doc.Datasets) != 1 {
		t.Fatalf("the golden page has %d datasets, expected exactly 1", len(doc.Datasets))
	}
	return doc.Datasets[0]
}

func countTypes(n models.NodeJSON) map[string]int {
	out := map[string]int{}
	var walk func(models.NodeJSON)
	walk = func(node models.NodeJSON) {
		out[node.Type]++
		for _, c := range node.Children {
			walk(c)
		}
	}
	walk(n)
	return out
}

func columnFields(ds models.Dataset) []string {
	out := make([]string, 0, len(ds.Columns))
	for _, c := range ds.Columns {
		out = append(out, c.Field)
	}
	return out
}

// uniform reports whether every pixel is identical — the signature of a page
// that laid out to nothing.
func uniform(pix []uint8) bool {
	if len(pix) < 8 {
		return true
	}
	first := pix[:4]
	for i := 4; i+4 <= len(pix); i += 4 {
		if !equalBytes(first, pix[i:i+4]) {
			return false
		}
	}
	return true
}

func equalBytes(a, b []uint8) bool {
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// TestCompositePrimitives_AreStable pins the composite vocabulary: it is the
// only enumerated half of the primitive surface, so layer 1's prompt is written
// against exactly this list.
func TestCompositePrimitives_AreStable(t *testing.T) {
	want := []string{
		"actions", "alert", "buttongroup", "card", "chart", "detail", "dialog", "flowstrip", "form", "list",
		"nav", "page", "repeater", "row", "section", "statstrip", "stepper", "table", "tabs", "toolbar", "tree",
	}
	got := CompositePrimitives()
	sort.Strings(want)
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("composites = %v, want %v", got, want)
	}
}

package pagecheck

import (
	"fmt"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/cards"
	"example.com/garnish/conformance"
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/editors"
	"github.com/ricochet2200/glimmer/inputs"
)

// docOf builds a document declaring the given root children, each a
// Label unless the caller overrides the type through props.
func docOf(children ...models.NodeJSON) *models.Document {
	return &models.Document{Root: models.NodeJSON{Type: "Container", ID: "root", Children: children}}
}

func labelNode(id, text string) models.NodeJSON {
	return models.NodeJSON{Type: "Label", ID: id, Props: map[string]interface{}{"text": text}}
}

func checkUndeclared(t *testing.T, compiled core.Widget, doc *models.Document) []conformance.Finding {
	t.Helper()
	got := CheckUndeclaredRunning(compiled, doc, catalog.New(), "test")
	for _, f := range got {
		if f.Rule != conformance.RuleUndeclaredRunning {
			t.Errorf("finding under wrong rule: %+v", f)
		}
		if f.Severity != conformance.Advisory {
			t.Errorf("undeclared-running must stay Advisory: %+v", f)
		}
		if f.File != "test" {
			t.Errorf("finding must carry the document name in File: %+v", f)
		}
	}
	return got
}

func TestUndeclaredRunningOnlyWidget(t *testing.T) {
	compiled := inputs.NewContainer("root")
	compiled.AddChild(inputs.NewLabel("declared", "Declared"))
	compiled.AddChild(inputs.NewLabel("ghost", "Boo"))
	got := checkUndeclared(t, compiled, docOf(labelNode("declared", "Declared")))
	if len(got) != 1 {
		t.Fatalf("want exactly one running-only finding, got %v", got)
	}
	if !strings.Contains(got[0].Message, "widget ghost:") ||
		!strings.Contains(got[0].Message, "declare the widget in Build()") ||
		!strings.Contains(got[0].Message, "SetVisible(false)") {
		t.Errorf("finding must name the widget and the fix, got %q", got[0].Message)
	}
}

func TestUndeclaredExtraChildren(t *testing.T) {
	compiled := inputs.NewContainer("root")
	parent := inputs.NewContainer("parent")
	parent.AddChild(inputs.NewLabel("declared", "Declared"))
	parent.AddChild(inputs.NewLabel("extra", "Extra"))
	compiled.AddChild(parent)
	doc := docOf(models.NodeJSON{Type: "Container", ID: "parent", Children: []models.NodeJSON{
		labelNode("declared", "Declared"),
	}}, labelNode("extra", "Extra"))
	got := checkUndeclared(t, compiled, doc)
	if len(got) != 1 {
		t.Fatalf("want exactly one extra-children finding, got %v", got)
	}
	if !strings.Contains(got[0].Message, "widget parent:") ||
		!strings.Contains(got[0].Message, "extra") ||
		!strings.Contains(got[0].Message, "declare the extra children in Build()") {
		t.Errorf("finding must name the parent and the fix, got %q", got[0].Message)
	}
}

func TestUndeclaredExtraChildrenByType(t *testing.T) {
	compiled := inputs.NewContainer("root")
	parent := inputs.NewContainer("parent")
	parent.AddChild(inputs.NewLabel("", "Unnamed"))
	compiled.AddChild(parent)
	doc := docOf(models.NodeJSON{Type: "Container", ID: "parent"})
	got := checkUndeclared(t, compiled, doc)
	if len(got) != 1 {
		t.Fatalf("want exactly one extra-children finding, got %v", got)
	}
	if !strings.Contains(got[0].Message, "*inputs.Label") {
		t.Errorf("id-less extra child must be named by type, got %q", got[0].Message)
	}
}

func TestUndeclaredGoCellBuilder(t *testing.T) {
	compiled := inputs.NewContainer("root")
	tree := inputs.NewTable("grid")
	tree.CellFor = func(*inputs.TreeNode, int) core.Widget { return inputs.NewLabel("", "cell") }
	compiled.AddChild(tree)
	doc := docOf(models.NodeJSON{Type: "Table", ID: "grid"})
	got := checkUndeclared(t, compiled, doc)
	if len(got) != 1 {
		t.Fatalf("want exactly one cell-builder finding, got %v", got)
	}
	if !strings.Contains(got[0].Message, "widget grid:") ||
		!strings.Contains(got[0].Message, "Tree.CellFor") ||
		!strings.Contains(got[0].Message, "declare the column's cell as a CellTemplate") {
		t.Errorf("finding must name the widget and the fix, got %q", got[0].Message)
	}
}

func TestUndeclaredListSetCellFor(t *testing.T) {
	compiled := inputs.NewContainer("root")
	list := inputs.NewList("rows")
	list.SetCellFor(func(*inputs.TreeNode) core.Widget { return inputs.NewLabel("", "row") })
	compiled.AddChild(list)
	doc := docOf(models.NodeJSON{Type: "List", ID: "rows"})
	got := checkUndeclared(t, compiled, doc)
	if len(got) != 1 {
		t.Fatalf("want exactly one cell-builder finding, got %v", got)
	}
	if !strings.Contains(got[0].Message, "widget rows:") {
		t.Errorf("finding must name the list, got %q", got[0].Message)
	}
}

func TestUndeclaredMatchingCardReportsNothing(t *testing.T) {
	compiled := inputs.NewContainer("root")
	compiled.AddChild(inputs.NewLabel("same", "Same"))
	compiled.AddChild(inputs.NewButton("go", "Go"))
	doc := docOf(labelNode("same", "Same"), models.NodeJSON{Type: "Button", ID: "go", Props: map[string]interface{}{"text": "Go"}})
	if got := checkUndeclared(t, compiled, doc); len(got) != 0 {
		t.Errorf("a card built exactly as its file declares must report nothing, got %v", got)
	}
}

func TestUndeclaredDeclaredHiddenShownByConstructorNotReported(t *testing.T) {
	compiled := inputs.NewContainer("root")
	compiled.AddChild(inputs.NewLabel("sometimes", "Shown"))
	doc := docOf(models.NodeJSON{Type: "Label", ID: "sometimes", Props: map[string]interface{}{"text": "Shown", "Visible": false}})
	if got := checkUndeclared(t, compiled, doc); len(got) != 0 {
		t.Errorf("a widget the file declares hidden and the constructor shows is preview-parity's finding, not this check's, got %v", got)
	}
}

func TestUndeclaredSkipsDataSourceSubtree(t *testing.T) {
	compiled := inputs.NewContainer("root")
	tree := inputs.NewTree("grid")
	tree.SetSource(&inputs.SliceSource[inputs.Row]{Items: []inputs.Row{{Key: "1", Label: "One"}}, Row: func(r inputs.Row) inputs.Row { return r }})
	tree.AddChild(inputs.NewLabel("row-child", "Row"))
	compiled.AddChild(tree)
	doc := docOf(models.NodeJSON{Type: "Tree", ID: "grid"})
	if got := checkUndeclared(t, compiled, doc); len(got) != 0 {
		t.Errorf("nothing below a data-source widget must be reported, got %v", got)
	}
}

func TestUndeclaredSkipsNestedRegisteredWidgetInternals(t *testing.T) {
	// A nested registered project widget (its own .glimmer.go) is judged
	// itself — an undeclared nested widget is reported once — but its
	// internals are its own file's business: the pages or cards sweep
	// checks them against that file. AccessRequestCard's internals are
	// undeclared against a bare container document, so walking below it
	// would report them all; the skip must keep the count to the card
	// itself.
	compiled := inputs.NewContainer("root")
	compiled.AddChild(cards.NewAccessRequestCard())
	doc := docOf()
	got := checkUndeclared(t, compiled, doc)
	if len(got) != 1 {
		t.Fatalf("want exactly one finding (the nested card itself), got %v", got)
	}
	if !strings.Contains(got[0].Message, "widget access-request-card:") {
		t.Errorf("the single finding must be the nested card, got %q", got[0].Message)
	}
}

func TestUndeclaredSkipsDocumentDrivenSubtree(t *testing.T) {
	compiled := inputs.NewContainer("root")
	ed := editors.NewEditor("doc", nil)
	ed.AddChild(inputs.NewLabel("doc-child", "Doc"))
	compiled.AddChild(ed)
	doc := docOf(models.NodeJSON{Type: "Editor", ID: "doc"})
	if got := checkUndeclared(t, compiled, doc); len(got) != 0 {
		t.Errorf("nothing below a document-driven widget must be reported, got %v", got)
	}
}

func TestUndeclaredSkipsChatSubtree(t *testing.T) {
	compiled := inputs.NewContainer("root")
	chat := inputs.NewChat("chat")
	chat.AddChild(inputs.NewLabel("chat-child", "Hi"))
	compiled.AddChild(chat)
	doc := docOf(models.NodeJSON{Type: "Chat", ID: "chat"})
	if got := checkUndeclared(t, compiled, doc); len(got) != 0 {
		t.Errorf("nothing below a chat transcript must be reported, got %v", got)
	}
}

func TestUndeclaredSkipsTooltipIDs(t *testing.T) {
	compiled := inputs.NewContainer("root")
	compiled.AddChild(inputs.NewLabel("note_tooltip", "X"))
	doc := docOf(labelNode("note_tooltip", "Y"))
	if got := checkUndeclared(t, compiled, doc); len(got) != 0 {
		t.Errorf("ids ending in _tooltip must not be reported, got %v", got)
	}
}

func TestUndeclaredNilPreviewReportsNothing(t *testing.T) {
	compiled := inputs.NewContainer("root")
	compiled.AddChild(inputs.NewLabel("ghost", "Boo"))
	if got := CheckUndeclaredRunning(compiled, &models.Document{Root: models.NodeJSON{Type: "UnregisteredType", ID: "root"}}, catalog.New(), "test"); len(got) != 0 {
		t.Errorf("a nil preview must report nothing, got %v", got)
	}
}

func TestUndeclaredPreviewOnlyIDsNotReported(t *testing.T) {
	compiled := inputs.NewContainer("root")
	compiled.AddChild(inputs.NewLabel("declared", "Declared"))
	doc := docOf(labelNode("declared", "Declared"), labelNode("phantom", "Phantom"))
	if got := checkUndeclared(t, compiled, doc); len(got) != 0 {
		t.Errorf("ids only in the preview stay skipped, got %v", got)
	}
}

func TestUndeclaredRunningOnlyNotCountedTwice(t *testing.T) {
	compiled := inputs.NewContainer("root")
	parent := inputs.NewContainer("parent")
	parent.AddChild(inputs.NewLabel("ghost", "Boo"))
	compiled.AddChild(parent)
	doc := docOf(models.NodeJSON{Type: "Container", ID: "parent"})
	got := checkUndeclared(t, compiled, doc)
	if len(got) != 1 {
		t.Fatalf("a running-only child must be reported once, not as running-only and extra children, got %v", got)
	}
	if !strings.Contains(got[0].Message, "widget ghost:") {
		t.Errorf("the single finding must be the running-only one, got %q", got[0].Message)
	}
}

// TestDocumentDrivenTypesStillExist fails on an entry whose type no longer
// exists in the packages the sweep meets: each listed type must be a real
// widget type whose %T name the map keys on, and a probe instance of each
// must be recognised by isDocumentDriven.
func TestDocumentDrivenTypesStillExist(t *testing.T) {
	if len(documentDrivenTypes) == 0 {
		t.Fatal("documentDrivenTypes is empty: the sweep meets document-driven widgets")
	}
	probes := map[string]core.Widget{
		"*widgets.Canvas":    &widgets.Canvas{},
		"*cards.GlimmerView": &cards.GlimmerView{},
		"*editors.Editor":    editors.NewEditor("doc", nil),
		"*inputs.Chat":       inputs.NewChat("chat"),
	}
	if len(probes) != len(documentDrivenTypes) {
		t.Fatalf("documentDrivenTypes has %d entries, probes cover %d — add a probe for each new entry", len(documentDrivenTypes), len(probes))
	}
	for key, w := range probes {
		if _, ok := documentDrivenTypes[key]; !ok {
			t.Errorf("documentDrivenTypes has no entry for %s", key)
		}
		if got := fmt.Sprintf("%T", w); got != key {
			t.Errorf("probe %s names %s — the type no longer exists under that name", key, got)
		}
		if !isDocumentDriven(w) {
			t.Errorf("isDocumentDriven(%s) = false", key)
		}
	}
}

package pagegen

import (
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
)

// Page names come from a text field a person types into. Everything in this
// file is a name someone could plausibly enter, and every one of them used to
// produce a file the designer writes and then cannot open — reported, if at
// all, as a parse error a long way from the name that caused it.

func pageFor(t *testing.T, name string) (*Page, *catalog.Registry) {
	t.Helper()
	reg := catalog.New()
	page, _ := NewResolver(reg, []EntitySpec{{
		Kind: EntityTable, Name: "Thing",
		Fields: []FieldSpec{{Name: "id", SQLType: "uuid", PK: true}, {Name: "label", SQLType: "text"}},
	}}).ResolvePage(PageLayout{
		Name: name,
		Root: Block{Primitive: "page", Children: []Block{
			{Primitive: "table", Entity: "Thing"},
			{Primitive: "form", Entity: "Thing"},
		}},
	})
	return page, reg
}

// troublesomeNames is the corpus: keywords, package qualifiers, names that
// normalise to nothing, and names that start with a digit.
var troublesomeNames = []string{
	// Go keywords — the receiver variable is named after the type.
	"type", "func", "range", "select", "package", "var", "const", "for", "if",
	"go", "map", "chan", "interface", "struct", "return", "import", "switch",
	// Package qualifiers the emitted file imports.
	"layout", "theme", "catalog", "core", "inputs", "dialogs",
	// Nothing survives identifier normalisation.
	"é", "🙂", "--", "..", "_", "-", "   ", "!!!", "…",
	// Leading digits.
	"123", "123abc", "1", "42 pages",
	// Ordinary but awkward.
	"My Page", "my-page", "my_page", "MyPage", "a.b", "a/b",
	"Order Date", "orderDate", "ORDER", "page", "Page",
}

// TestPageNamesProduceParseableFiles checks that whatever the name, the emitted
// file is syntactically Go.
//
// Parsing is not type-checking: a receiver that shadows an imported package
// parses fine and fails to compile. Two things cover that gap —
// TestReceiverDoesNotShadowAnImport below, which is a cheap textual check that
// still runs under -short, and pagetemplates' TestTroublesomePageNamesCompile,
// which runs a real compiler over the same names and is the authority.
func TestPageNamesProduceParseableFiles(t *testing.T) {
	for _, name := range troublesomeNames {
		t.Run(name, func(t *testing.T) {
			page, reg := pageFor(t, name)
			src, _, err := EmitPage(reg, page, "pages")
			if err != nil {
				t.Fatalf("EmitPage(%q): %v\n%s", name, err, src)
			}
			if _, err := parser.ParseFile(token.NewFileSet(), page.FileName, src, parser.AllErrors); err != nil {
				t.Fatalf("page named %q emitted source that is not Go: %v\n%s", name, err, src)
			}
		})
	}
}

// The Page type states this as an invariant, and goread depends on it: it finds
// Build() by deriving the receiver type from the file name. When the two
// disagree the page reads back as having no Build method at all.
func TestPageFileNameAndTypeNameAlwaysAgree(t *testing.T) {
	for _, name := range troublesomeNames {
		t.Run(name, func(t *testing.T) {
			page, _ := pageFor(t, name)
			derived := models.DeriveReceiverTypeName(page.FileName)
			if derived != page.TypeName {
				t.Errorf("page named %q: FileName %q derives receiver %q but TypeName is %q",
					name, page.FileName, derived, page.TypeName)
			}
		})
	}
}

// A file name with no stem is a dotfile, invisible in the explorer and
// ambiguous to every tool that splits on the extension.
func TestPageFileNameAlwaysHasAStem(t *testing.T) {
	for _, name := range troublesomeNames {
		t.Run(name, func(t *testing.T) {
			page, _ := pageFor(t, name)
			stem := strings.TrimSuffix(page.FileName, ".glimmer.go")
			if stem == "" {
				t.Errorf("page named %q produced file name %q, which has no stem", name, page.FileName)
			}
			if strings.HasPrefix(page.FileName, ".") {
				t.Errorf("page named %q produced hidden file %q", name, page.FileName)
			}
			if strings.ContainsAny(stem, `/\:*?"<>| `) {
				t.Errorf("page named %q produced file name %q containing a path or shell metacharacter",
					name, page.FileName)
			}
		})
	}
}

// The receiver variable gowrite emits is the type name lower-cased. If that
// collides with a package the file imports, every qualified call inside Build
// resolves against the receiver instead — a page named "layout" could not use
// layout.NewVerticalLayout in its own Build method.
//
// This reads the emitted text rather than compiling it, so it is fast enough to
// run under -short. pagetemplates' compile_test.go proves the same thing with a
// compiler; keep both, because this one is the version that runs on every quick
// loop.
func TestReceiverDoesNotShadowAnImport(t *testing.T) {
	for _, name := range []string{"layout", "theme", "catalog", "core", "inputs"} {
		t.Run(name, func(t *testing.T) {
			page, reg := pageFor(t, name)
			src, _, err := EmitPage(reg, page, "pages")
			if err != nil {
				t.Fatalf("EmitPage: %v", err)
			}
			text := string(src)
			// Find the receiver variable in "func (x *T) Build()".
			i := strings.Index(text, ") Build()")
			if i < 0 {
				t.Fatalf("no Build method emitted\n%s", text)
			}
			open := strings.LastIndex(text[:i], "func (")
			recv := strings.Fields(text[open+len("func (") : i])
			if len(recv) == 0 {
				t.Fatalf("could not read the receiver\n%s", text)
			}
			if recv[0] == name {
				t.Errorf("page named %q emitted a receiver variable %q that shadows the imported package",
					name, recv[0])
			}
		})
	}
}

// Two different names must not quietly land on the same file, or creating the
// second silently overwrites the first.
func TestDistinctNamesStayDistinct(t *testing.T) {
	seen := map[string]string{}
	for _, name := range []string{"Orders", "orders", "ORDERS", "order s"} {
		page, _ := pageFor(t, name)
		if prior, clash := seen[page.FileName]; clash {
			t.Logf("names %q and %q both map to %q — case-folding collision (expected on a "+
				"case-insensitive filesystem, but worth knowing)", prior, name, page.FileName)
		}
		seen[page.FileName] = name
	}
	// Genuinely different names must not collide.
	a, _ := pageFor(t, "Invoices")
	b, _ := pageFor(t, "Customers")
	if a.FileName == b.FileName {
		t.Errorf("distinct names collided on %q", a.FileName)
	}
}

// An ordinary name must survive untouched — the repairs above must not be
// paid for by mangling the common case.
func TestOrdinaryNamesAreNotMangled(t *testing.T) {
	cases := map[string][2]string{
		"Customer Edit": {"customer_edit.glimmer.go", "CustomerEdit"},
		"orders":        {"orders.glimmer.go", "Orders"},
		"Order Date":    {"order_date.glimmer.go", "OrderDate"},
		"my-page":       {"my_page.glimmer.go", "MyPage"},
	}
	for name, want := range cases {
		t.Run(name, func(t *testing.T) {
			page, _ := pageFor(t, name)
			if page.FileName != want[0] || page.TypeName != want[1] {
				t.Errorf("page %q -> (%q, %q), want (%q, %q)",
					name, page.FileName, page.TypeName, want[0], want[1])
			}
		})
	}
}

// Node IDs are prefixed with the page slug and must stay unique whatever the
// name does — gowrite names one variable per node.
func TestNodeIDsStayUniqueForAnyPageName(t *testing.T) {
	for _, name := range troublesomeNames {
		t.Run(name, func(t *testing.T) {
			page, _ := pageFor(t, name)
			seen := map[string]bool{}
			var visit func(models.NodeJSON)
			visit = func(n models.NodeJSON) {
				if n.ID != "" {
					if seen[n.ID] {
						t.Errorf("duplicate node ID %q for page name %q", n.ID, name)
					}
					seen[n.ID] = true
				}
				for _, k := range n.Children {
					visit(k)
				}
			}
			visit(page.Document.Root)
		})
	}
}

// TestChildLabelledLikeThePageDoesNotCollide is the regression for a defect the
// widget×field sweep in emit_sweep_test.go turned up: a page named "Reports"
// holding a button labelled "Reports" emitted a file that would not read back,
// so Generate returned an error for a spec that is not even unusual.
//
// The document's own ids were fine — root "root", child "reports". The clash
// was in the emitted Go: gowrite declares the receiver as a variable named
// after the type, goread reads that variable as a widget, and the child had
// taken the bare page slug (id() skips the prefix when the id already IS the
// prefix, so as not to write "reports-reports"). Two widgets, one identity.
//
// It is swept over the whole troublesome-name corpus rather than pinned on one
// name, because the collision is between two independent normalisations of the
// same text and the interesting cases are the ones where they disagree.
func TestChildLabelledLikeThePageDoesNotCollide(t *testing.T) {
	for _, name := range troublesomeNames {
		t.Run(name, func(t *testing.T) {
			reg := catalog.New()
			page, _ := NewResolver(reg, nil).ResolvePage(PageLayout{
				Name: name,
				Root: Block{Primitive: "page", Children: []Block{
					{Primitive: "Button", Props: map[string]any{"Text": name}},
					{Primitive: "Label", Props: map[string]any{"Text": name}},
				}},
			})
			src, _, err := EmitPage(reg, page, "pages")
			if err != nil {
				t.Fatalf("a child labelled like its page must still emit a readable file: %v\n%s", err, src)
			}
			// The receiver is a widget too, as far as the emitted file is
			// concerned, so no node may share its name.
			receiver := models.ReceiverVarName(page.TypeName)
			var visit func(models.NodeJSON)
			visit = func(n models.NodeJSON) {
				if n.ID == receiver {
					t.Errorf("node %q takes the receiver's own name for page %q", n.ID, name)
				}
				for _, k := range n.Children {
					visit(k)
				}
			}
			for _, k := range page.Document.Root.Children {
				visit(k)
			}
		})
	}
}

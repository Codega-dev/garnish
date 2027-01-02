package servedpage_test

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/servedpage"
	"example.com/garnish/app/sourcetrip"
	"example.com/garnish/app/views"
	"example.com/garnish/cards"
	glimmer "github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/core"
)

// The designer, where a page is drawn, and an application, where people use it, must
// make the same widgets of it.
func TestSameAsTheDesigner(t *testing.T) {
	raw, err := os.ReadFile("testdata/tasks.glimmer.go")
	if err != nil {
		t.Fatal(err)
	}
	reg := catalog.New()
	doc, reasons := views.DocFromGoSource("tasks.glimmer.go", raw, reg)
	if len(reasons) > 0 {
		t.Fatal(reasons)
	}
	designers := cards.Materialize(reg, &models.Document{Root: doc.Root})
	names := []string{"Label", "Container", "Checkbox", "TextInput", "Button", "Tree"}
	page, err := servedpage.New("tasks", string(raw), servedpage.Options{Owner: "tasks", Words: servedpage.NewVocabulary(names...), Call: noAnswer})
	if err != nil {
		t.Fatal(err)
	}
	want, got := describe(designers), describe(core.FindByID(page, "tasks-root"))
	if len(want) < 20 {
		t.Fatalf("the designer makes %q", want)
	}
	for _, line := range want {
		if !slices.Contains(got, line) {
			t.Errorf("only the designer has %s", line)
		}
	}
	for _, line := range got {
		if !slices.Contains(want, line) {
			t.Errorf("only the page has %s", line)
		}
	}
}

// describe has a line for each property of each widget that the page declares.
func describe(root core.Widget) (out []string) {
	for i, id := range []string{"tasks-note", "tasks-bar", "tasks-done", "tasks-find", "tasks-new", "tasks-list"} {
		w := core.FindByID(root, id)
		if w == nil {
			out = append(out, id+" is missing")
			continue
		}
		def, _ := glimmer.Get([]string{"Label", "Container", "Checkbox", "TextInput", "Button", "Tree"}[i])
		out = append(out, fmt.Sprintf("%s is a %T in %s, %d by %d", id, w, w.Parent().ID(), w.Base().Hints.StretchH, w.Base().Hints.StretchV))
		for _, f := range append(def.AllFields(), glimmer.CommonFields()...) {
			if f.Get != nil && f.Type != glimmer.FieldFunc {
				out = append(out, fmt.Sprintf("%s.%s = %v", id, f.Name, f.Get(w)))
			}
		}
	}
	return out
}

// A widget is made by the constructor that the page names, also where the catalog makes
// another one for its palette.
func TestConstructorsAreTheDesigners(t *testing.T) {
	for _, name := range []string{"Label", "Container", "Checkbox", "RadioButton", "ComboBox", "TextInput", "Button", "Tree", "Link", "Spacer", "Separator", "EmptyState", "ProgressBar", "Card", "Chip", "Notice"} {
		def, ok := glimmer.Get(name)
		if !ok {
			t.Fatalf("the catalog has no %s", name)
		}
		a, b := servedpage.Construct(name, "x"), sourcetrip.Construct("*inputs."+name, "x", nil)
		for _, f := range def.AllFields() {
			if f.Get == nil || f.Type == glimmer.FieldFunc || slices.Contains(servedpage.ConstructorFields()[name], f.Name) {
				continue // the designer has words of its own for a widget without any
			}
			if got, want := fmt.Sprint(f.Get(a)), fmt.Sprint(f.Get(b)); got != want {
				t.Errorf("a new %s has %s %q, and the designer's %q", name, f.Name, got, want)
			}
		}
	}
}

// The fields that a constructor takes are the designer's.
func TestConstructorFieldsAreTheDesigners(t *testing.T) {
	for typeName, want := range servedpage.ConstructorFields() {
		if got := sourcetrip.CtorFields("*inputs." + typeName); !slices.Equal(got, want) {
			t.Errorf("New%s takes %v, and the designer has %v", typeName, want, got)
		}
	}
}

func noAnswer(string, map[string]any, func(json.RawMessage, error)) {}

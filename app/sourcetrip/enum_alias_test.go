package sourcetrip

import (
	"go/parser"
	"strings"
	"testing"

	"example.com/garnish/app/widgetschema"
)

func treeField(t *testing.T, name string) widgetschema.Field {
	t.Helper()
	for _, f := range widgetschema.WidgetRegistry["*inputs.Tree"].ConfigFields {
		if f.Name == name {
			return f
		}
	}
	t.Fatalf("no Tree field %s", name)
	return widgetschema.Field{}
}

// TestEnumAliasesReadToOneValue: inputs.SelectionMulti is an alias of
// selection.Multi, and a legacy save stored the alias spelling. Every spelling
// of one value reads to the catalog's option, so the same value is not two
// documents, and the emitter writes the one canonical spelling.
func TestEnumAliasesReadToOneValue(t *testing.T) {
	f := treeField(t, "Selection")
	var want interface{}
	for _, src := range []string{"inputs.SelectionMulti", "selection.Multi", "SelectionMulti", "Multi"} {
		e, err := parser.ParseExpr(src)
		if err != nil {
			t.Fatal(err)
		}
		got, ok := goExprToPropValue(f, e)
		if !ok {
			t.Fatalf("%s: not read", src)
		}
		if want == nil {
			want = got
		}
		if got != want {
			t.Errorf("%s read to %v, want %v", src, got, want)
		}
	}
	if want != "Multi" {
		t.Errorf("document value = %v, want the catalog option name Multi", want)
	}

	// A stored legacy spelling emits the same canonical constant.
	for _, stored := range []interface{}{"SelectionMulti", "Multi", 1} {
		props := map[string]interface{}{"Selection": stored}
		lines, _, _ := Emit("*inputs.Tree", "tree", "tree", props)
		if !strings.Contains(strings.Join(lines, "\n"), "tree.Selection = selection.Multi") {
			t.Errorf("stored %v emitted %v, want tree.Selection = selection.Multi", stored, lines)
		}
	}
}

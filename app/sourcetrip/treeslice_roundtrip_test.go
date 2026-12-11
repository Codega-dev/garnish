package sourcetrip

import (
	"go/parser"
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/widgetschema"
)

// filtersField locates the OpenFileDialog Filters schema entry: the
// struct-slice field with a nested []string member this test covers.
func filtersField(t *testing.T) widgetschema.Field {
	t.Helper()
	for _, f := range widgetschema.WidgetRegistry["*files.OpenFileDialog"].ConfigFields {
		if f.Name == "Filters" {
			return f
		}
	}
	t.Fatal("Filters field missing from *files.OpenFileDialog schema")
	return widgetschema.Field{}
}

// TestTreeSliceNestedStringSliceRoundTrip covers struct-slice element
// fields that are themselves slices (a file filter's Patterns): parse must
// recover them into props and emit must write them back, or a designer save
// silently turns a typed filter into a match-all.
func TestTreeSliceNestedStringSliceRoundTrip(t *testing.T) {
	field := filtersField(t)
	expr, err := parser.ParseExpr(`[]files.FileFilter{{Label: "All files (*)"}, {Label: "Go files (*.go)", Patterns: []string{"*.go", "*.glimmer.go"}}}`)
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	v, ok := goExprToPropValue(field, expr)
	if !ok {
		t.Fatal("nested Patterns dropped on parse")
	}
	items, _ := v.([]interface{})
	if len(items) != 2 {
		t.Fatalf("parsed items = %d, want 2", len(items))
	}
	second, _ := items[1].(map[string]interface{})
	if got := second["Patterns"]; !reflect.DeepEqual(got, []interface{}{"*.go", "*.glimmer.go"}) {
		t.Fatalf("parsed Patterns = %v, want [*.go *.glimmer.go]", got)
	}

	lit, _, ok := fieldToGoLit(field, v)
	if !ok {
		t.Fatal("nested Patterns dropped on emit")
	}
	if !strings.Contains(lit, `Patterns: []string{"*.go", "*.glimmer.go"}`) {
		t.Errorf("emitted literal lost Patterns:\n%s", lit)
	}

	// Full circle: the emission re-parses to identical props.
	expr2, err := parser.ParseExpr(lit)
	if err != nil {
		t.Fatalf("re-parse emission: %v", err)
	}
	v2, ok := goExprToPropValue(field, expr2)
	if !ok {
		t.Fatal("re-parse of emission failed")
	}
	if !reflect.DeepEqual(v2, v) {
		t.Errorf("round-trip mismatch:\nfirst:  %#v\nsecond: %#v", v, v2)
	}
}

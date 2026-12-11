package sourcetrip

import (
	"go/ast"
	"go/parser"
	"reflect"
	"testing"

	"example.com/garnish/app/widgetschema"
)

func mustParseExpr(t *testing.T, src string) ast.Expr {
	t.Helper()
	e, err := parser.ParseExpr(src)
	if err != nil {
		t.Fatalf("parse %q: %v", src, err)
	}
	return e
}

// Selection state round-trips as a whole-map literal: an index list in,
// `map[int]bool{…}` out, the same list back.
func TestSelectedMapRoundTrip(t *testing.T) {
	f := widgetschema.Field{Name: "Selected", GoType: "map[int]bool"}
	lit, _, ok := fieldToGoLit(f, []interface{}{1})
	if !ok {
		t.Fatalf("fieldToGoLit refused an index list")
	}
	if lit != "map[int]bool{1: true}" {
		t.Fatalf("emit = %q, want map[int]bool{1: true}", lit)
	}
	back, ok := goExprToPropValue(f, mustParseExpr(t, lit))
	if !ok {
		t.Fatalf("goExprToPropValue refused the map literal")
	}
	got, ok := back.([]int)
	if !ok || !reflect.DeepEqual(got, []int{1}) {
		t.Fatalf("parse = %#v, want []int{1}", back)
	}
	if lit2, _, ok := fieldToGoLit(f, back); !ok || lit2 != lit {
		t.Fatalf("re-emit = %q, want %q", lit2, lit)
	}
}

// Chart frames round-trip as data.NewFrame literals with typed columns.
func TestChartFramesRoundTrip(t *testing.T) {
	frames := []interface{}{
		map[string]interface{}{"Name": "by region", "Columns": []interface{}{
			map[string]interface{}{"Name": "region", "Kind": "string",
				"Values": []interface{}{"us-east", "us-west"}},
			map[string]interface{}{"Name": "requests", "Kind": "number",
				"Values": []interface{}{420.0, 315.0}},
		}},
	}
	lit, ok := emitChartFramesLit(frames)
	if !ok {
		t.Fatalf("emitChartFramesLit refused static frames")
	}
	call, ok := mustParseExpr(t, `c.SetFrames(`+lit+`)`).(*ast.CallExpr)
	if !ok {
		t.Fatalf("emitted frames do not parse as a call: %q", lit)
	}
	back, ok := decodeChartFramesCall(call.Args)
	if !ok {
		t.Fatalf("decodeChartFramesCall refused the emitted call")
	}
	relit, ok := emitChartFramesLit(back)
	if !ok || relit != lit {
		t.Fatalf("re-emit = %q, want %q", relit, lit)
	}
}

// stepCompleted keeps only `true`: false is the default, and keeping it
// would re-emit a line the first write never had.
func TestStepCompletedKeepsTrueOnly(t *testing.T) {
	props := map[string]interface{}{}
	trueIdent := &ast.Ident{Name: "true"}
	if !parseSpecialAssign("*inputs.Stepper",
		SetterCall{Name: "stepCompleted", Args: []ast.Expr{trueIdent}, IsAssign: true}, props) {
		t.Fatalf("stepCompleted(true) was not accepted")
	}
	if props["stepCompleted"] != true {
		t.Fatalf("props = %v, want stepCompleted=true", props)
	}
	props = map[string]interface{}{}
	if !parseSpecialAssign("*inputs.Stepper",
		SetterCall{Name: "stepCompleted", Args: []ast.Expr{&ast.Ident{Name: "false"}}, IsAssign: true}, props) {
		t.Fatalf("stepCompleted(false) was not accepted")
	}
	if _, kept := props["stepCompleted"]; kept {
		t.Fatalf("stepCompleted(false) must not be kept, got %v", props)
	}
}

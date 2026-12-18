package sourcetrip

import (
	"go/parser"
	"testing"

	"example.com/garnish/app/widgetschema"
)

// labelTypographyField returns *inputs.Label's Typography field from the
// generated schema.
func labelTypographyField(t *testing.T) widgetschema.Field {
	t.Helper()
	for _, f := range widgetschema.WidgetRegistry["*inputs.Label"].ConfigFields {
		if f.Name == "Typography" {
			return f
		}
	}
	t.Fatal("no Typography field on *inputs.Label")
	return widgetschema.Field{}
}

// TestDisplayReadsAsDisplaySmall: UITextStyleDisplay is a deprecated alias of
// UITextStyleDisplaySmall, and the schema names value 9 by the Small spelling.
// A file or saved props spelling the old name must read to the same document
// value as the current one, and the value itself must name the current option.
func TestDisplayReadsAsDisplaySmall(t *testing.T) {
	f := labelTypographyField(t)
	var want interface{}
	for _, src := range []string{"theme.UITextStyleDisplay", "theme.UITextStyleDisplaySmall"} {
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
	if want != "UITextStyleDisplaySmall" {
		t.Errorf("document value = %v, want the catalog option name UITextStyleDisplaySmall", want)
	}

	if got := enumNameFromAny(f, 9); got != "UITextStyleDisplaySmall" {
		t.Errorf("enumNameFromAny(f, 9) = %q, want UITextStyleDisplaySmall", got)
	}
}

package glimmervariantsrc

import (
	"go/parser"
	"go/token"
	"regexp"
	"strings"
	"testing"
)

// norm collapses runs of whitespace to single spaces so assertions ignore
// gofmt's field alignment padding.
var wsRun = regexp.MustCompile(`\s+`)

func norm(s string) string { return wsRun.ReplaceAllString(s, " ") }

// The fixtures mirror the real glimmer variants_builtin.go registration shapes:
// a RegisterEnumVariants slice (Button/Chip/Tree/… — every built-in variant that
// lifts a typed enum) and a full catalog.Variant literal (CheckboxTask). Style is
// expressed as ordinary field overrides now, so there is no StyleBaseNames loop.

const inputsFixture = `package inputs

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/theme"
)

func registerBuiltinVariants() {
	catalog.RegisterEnumVariants("Button", "Variant", []catalog.EnumVariant{
		{Name: "Filled", Value: theme.ButtonFilled},
		{Name: "Outlined", Value: theme.ButtonOutlined},
		{Name: "Nav", Value: theme.ButtonNav},
	})

	catalog.RegisterBuiltinVariant(catalog.Variant{
		Base:           "Checkbox",
		Name:           "CheckboxTask",
		Summary:        "Task checkbox: checked labels render struck-through and dimmed.",
		FieldOverrides: []catalog.FieldOverride{{Field: "StrikeOnComplete", Value: true}},
	})

	catalog.RegisterEnumVariants("Chip", "Variant", []catalog.EnumVariant{
		{Name: "Filled", Value: ChipFilled, Summary: "Solid filled pill (MUI filled chip)."},
		{Name: "Outlined", Value: ChipOutlined, Summary: "Border-only, transparent fill."},
	})
}
`

// mustCompile parses out as a Go file to prove the rewrite is syntactically valid.
func mustCompile(t *testing.T, out string) {
	t.Helper()
	if _, err := parser.ParseFile(token.NewFileSet(), "out.go", out, parser.ParseComments); err != nil {
		t.Fatalf("rewritten source does not parse: %v\n---\n%s", err, out)
	}
}

func TestRewriteStructural_EditsExistingFullLiteral(t *testing.T) {
	out, err := RewriteStructural(inputsFixture, StructuralEdit{
		Base:    "Checkbox",
		Name:    "CheckboxTask",
		Summary: "Task checkbox: checked labels render struck-through and dimmed.",
		Overrides: []Override{
			{Field: "StrikeOnComplete", ValueExpr: "true"},
			{Field: "Dense", ValueExpr: "true"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	mustCompile(t, out)
	if !strings.Contains(out, `{Field: "Dense", Value: true}`) {
		t.Errorf("expected the new Dense override in the regenerated literal:\n%s", out)
	}
	// The wrapping call (RegisterBuiltinVariant) must be preserved.
	if !strings.Contains(out, "catalog.RegisterBuiltinVariant(catalog.Variant{") {
		t.Errorf("expected the RegisterBuiltinVariant wrapper preserved:\n%s", out)
	}
	// No duplicate registration introduced.
	if strings.Count(out, `"CheckboxTask"`) != 1 {
		t.Errorf("expected exactly one CheckboxTask literal:\n%s", out)
	}
}

func TestRewriteStructural_LiftsEnumPair(t *testing.T) {
	out, err := RewriteStructural(inputsFixture, StructuralEdit{
		Base:    "Chip",
		Name:    "Filled",
		Summary: "Solid filled pill (MUI filled chip).",
		Overrides: []Override{
			{Field: "Variant", ValueExpr: "ChipFilled"},
			{Field: "Elevated", ValueExpr: "true"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	mustCompile(t, out)
	// The Filled pair must be removed from the enum slice…
	if strings.Contains(out, `{Name: "Filled", Value: ChipFilled`) {
		t.Errorf("expected the Filled enum pair removed:\n%s", out)
	}
	// …the Outlined pair must remain…
	if !strings.Contains(out, `{Name: "Outlined", Value: ChipOutlined`) {
		t.Errorf("expected the Outlined enum pair kept:\n%s", out)
	}
	// …and a sibling RegisterBuiltinVariant must carry both overrides.
	if !strings.Contains(out, "catalog.RegisterBuiltinVariant(catalog.Variant{") {
		t.Errorf("expected a lifted RegisterBuiltinVariant call:\n%s", out)
	}
	if !strings.Contains(out, `{Field: "Variant", Value: ChipFilled}`) || !strings.Contains(out, `{Field: "Elevated", Value: true}`) {
		t.Errorf("expected both overrides in the lift:\n%s", out)
	}
}

// A style-typed override (a Button variant whose style is field overrides now)
// lifts the same enum-pair way as any structural override.
func TestRewriteStructural_LiftsButtonEnumPair(t *testing.T) {
	out, err := RewriteStructural(inputsFixture, StructuralEdit{
		Base:      "Button",
		Name:      "Outlined",
		Overrides: []Override{{Field: "Variant", ValueExpr: "theme.ButtonOutlined"}, {Field: "FullWidth", ValueExpr: "true"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	mustCompile(t, out)
	if strings.Contains(out, `{Name: "Outlined", Value: theme.ButtonOutlined`) {
		t.Errorf("expected the Outlined enum pair removed:\n%s", out)
	}
	if !strings.Contains(norm(out), `Name: "Outlined"`) {
		t.Errorf("expected a lifted Outlined literal:\n%s", out)
	}
	if !strings.Contains(out, `{Field: "FullWidth", Value: true}`) {
		t.Errorf("expected the FullWidth override:\n%s", out)
	}
	// The Filled/Nav pairs remain in the enum slice.
	if !strings.Contains(out, `{Name: "Filled", Value: theme.ButtonFilled`) {
		t.Errorf("expected the Filled enum pair kept:\n%s", out)
	}
}

func TestRewriteStructural_SecondEditFindsLiftedLiteral(t *testing.T) {
	// Lift once, then edit again: the second edit must locate the lifted literal
	// (case 1) rather than appending a duplicate.
	once, err := RewriteStructural(inputsFixture, StructuralEdit{
		Base: "Chip", Name: "Filled",
		Overrides: []Override{{Field: "Variant", ValueExpr: "ChipFilled"}, {Field: "FullWidth", ValueExpr: "true"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	twice, err := RewriteStructural(once, StructuralEdit{
		Base: "Chip", Name: "Filled",
		Overrides: []Override{{Field: "Variant", ValueExpr: "ChipFilled"}, {Field: "FullWidth", ValueExpr: "false"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	mustCompile(t, twice)
	if strings.Count(twice, `{Field: "FullWidth"`) != 1 {
		t.Errorf("expected exactly one FullWidth override after a second edit (no duplicate):\n%s", twice)
	}
	if !strings.Contains(twice, `{Field: "FullWidth", Value: false}`) {
		t.Errorf("expected the second edit's value:\n%s", twice)
	}
}

func TestRewriteStructural_UnknownVariant(t *testing.T) {
	_, err := RewriteStructural(inputsFixture, StructuralEdit{Base: "Chip", Name: "Nonexistent"})
	if err == nil {
		t.Fatal("expected an error for a variant with no registration in source")
	}
}

// A dev edit carrying descendant rules regenerates the literal with the
// Descendants section: role + child base as strings, per-override values
// as the caller's expressions.
func TestRewriteStructural_DescendantsRoundTrip(t *testing.T) {
	out, err := RewriteStructural(inputsFixture, StructuralEdit{
		Base:    "Checkbox",
		Name:    "CheckboxTask",
		Summary: "Task checkbox: checked labels render struck-through and dimmed.",
		Overrides: []Override{
			{Field: "StrikeOnComplete", ValueExpr: "true"},
		},
		Descendants: []DescendantEdit{
			{Role: "rule-field", Base: "ComboBox", Overrides: []Override{
				{Field: "Variant", ValueExpr: "theme.TextInputOutlined"},
			}},
			{Role: "rule-adder", Base: "Button", Overrides: []Override{
				{Field: "Variant", ValueExpr: "theme.ButtonOutlined"},
				{Field: "Size", ValueExpr: "theme.ButtonSizeSmall"},
			}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	mustCompile(t, out)
	nout := norm(out)
	if !strings.Contains(nout, `Descendants: []catalog.DescendantRule{`) {
		t.Errorf("expected the Descendants section in the regenerated literal:\n%s", out)
	}
	if !strings.Contains(nout, `{Role: "rule-field", Base: "ComboBox", Overrides: []catalog.FieldOverride{{Field: "Variant", Value: theme.TextInputOutlined}}}`) {
		t.Errorf("expected the rule-field rule with its child-base override:\n%s", out)
	}
	if !strings.Contains(nout, `{Field: "Size", Value: theme.ButtonSizeSmall}`) {
		t.Errorf("expected the adder Size override:\n%s", out)
	}
	// The base's own override still renders beside the new section.
	if !strings.Contains(nout, `{Field: "StrikeOnComplete", Value: true}`) {
		t.Errorf("expected the base override kept:\n%s", out)
	}
}

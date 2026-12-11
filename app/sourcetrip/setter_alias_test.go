package sourcetrip

import (
	"go/ast"
	"go/parser"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/inputs"
)

// setterCall parses `Name(args…)` (a method call) or `Name = value` (an
// assignment) into a SetterCall with no position, for ParseWithDrops tests.
func setterCall(t *testing.T, name, args string, isAssign bool) SetterCall {
	t.Helper()
	if isAssign {
		e, err := parser.ParseExpr(args)
		if err != nil {
			t.Fatalf("parse %q: %v", args, err)
		}
		return SetterCall{Name: name, Args: []ast.Expr{e}, IsAssign: true}
	}
	var exprs []ast.Expr
	if args != "" {
		e, err := parser.ParseExpr(args)
		if err != nil {
			t.Fatalf("parse %q: %v", args, err)
		}
		exprs = []ast.Expr{e}
	}
	return SetterCall{Name: name, Args: exprs}
}

// TestProgressBarSetValue: SetValue(f) reads as the Value field.
func TestProgressBarSetValue(t *testing.T) {
	call := parseCtorCall(t, `inputs.NewProgressBar("bar")`)
	_, props, drops, err := ParseWithDrops("*inputs.ProgressBar", call, []SetterCall{setterCall(t, "SetValue", "0.4", false)})
	if err != nil {
		t.Fatalf("ParseWithDrops: %v", err)
	}
	if len(drops) != 0 {
		t.Fatalf("drops = %+v, want none", drops)
	}
	if props["Value"] != 0.4 {
		t.Fatalf("Value = %#v, want 0.4", props["Value"])
	}
	w := Construct("*inputs.ProgressBar", "bar", props)
	bar, ok := w.(*inputs.ProgressBar)
	if !ok {
		t.Fatalf("Construct returned %T, want *inputs.ProgressBar", w)
	}
	if bar.Value != 0.4 {
		t.Errorf("live Value = %v, want 0.4", bar.Value)
	}
	lines, _, _ := Emit("*inputs.ProgressBar", "bar", "bar", props)
	if joined := strings.Join(lines, "\n"); !strings.Contains(joined, "bar.SetValue(0.4)") {
		t.Errorf("emitted source lost the value:\n%s", joined)
	}
}

// TestBadgeSetCountSetsVariantAndCount: SetCount(n) reads as Count plus
// Variant=BadgeCount, so the next emit writes the two field lines and the
// designer draws the number instead of a dot.
func TestBadgeSetCountSetsVariantAndCount(t *testing.T) {
	call := parseCtorCall(t, `inputs.NewBadge("badge")`)
	_, props, drops, err := ParseWithDrops("*inputs.Badge", call, []SetterCall{setterCall(t, "SetCount", "5", false)})
	if err != nil {
		t.Fatalf("ParseWithDrops: %v", err)
	}
	if len(drops) != 0 {
		t.Fatalf("drops = %+v, want none", drops)
	}
	if props["Count"] != 5 {
		t.Errorf("Count = %#v, want 5", props["Count"])
	}
	if props["Variant"] != "BadgeCount" {
		t.Errorf("Variant = %#v, want BadgeCount", props["Variant"])
	}
	w := Construct("*inputs.Badge", "badge", props)
	badge, ok := w.(*inputs.Badge)
	if !ok {
		t.Fatalf("Construct returned %T, want *inputs.Badge", w)
	}
	if badge.Variant != inputs.BadgeCount {
		t.Errorf("live Variant = %v, want BadgeCount", badge.Variant)
	}
	if badge.Count != 5 {
		t.Errorf("live Count = %v, want 5", badge.Count)
	}
	lines, _, _ := Emit("*inputs.Badge", "badge", "badge", props)
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "badge.Variant = inputs.BadgeCount") || !strings.Contains(joined, "badge.SetCount(5)") {
		t.Errorf("emitted source lost the variant or count:\n%s", joined)
	}
}

// TestCheckboxSetChecked: SetChecked(true) reads as the method-backed Checked
// field (glimmer's Checked/SetChecked pair, Plan 715) and saves back as the
// same call; SetChecked(false) is the default, so it is neither a drop nor
// written back.
func TestCheckboxSetChecked(t *testing.T) {
	call := parseCtorCall(t, `inputs.NewCheckbox("check", []string{"Agree"})`)
	_, props, drops, err := ParseWithDrops("*inputs.Checkbox", call, []SetterCall{setterCall(t, "SetChecked", "true", false)})
	if err != nil {
		t.Fatalf("ParseWithDrops: %v", err)
	}
	if len(drops) != 0 {
		t.Fatalf("drops = %+v, want none", drops)
	}
	if props["Checked"] != true {
		t.Fatalf("Checked = %#v, want true", props["Checked"])
	}
	lines, _, _ := Emit("*inputs.Checkbox", "check", "check", props)
	if joined := strings.Join(lines, "\n"); !strings.Contains(joined, "check.SetChecked(true)") {
		t.Errorf("emitted source lost the call:\n%s", joined)
	}
	_, props, drops, err = ParseWithDrops("*inputs.Checkbox", call, []SetterCall{setterCall(t, "SetChecked", "false", false)})
	if err != nil {
		t.Fatalf("ParseWithDrops: %v", err)
	}
	if len(drops) != 0 {
		t.Fatalf("drops = %+v, want none", drops)
	}
	if v, ok := props["Checked"]; ok && v != false {
		t.Errorf("Checked = %#v, want false or absent", v)
	}
	lines, _, _ = Emit("*inputs.Checkbox", "check", "check", props)
	if joined := strings.Join(lines, "\n"); strings.Contains(joined, "SetChecked(true)") {
		t.Errorf("SetChecked(false) saved as checked:\n%s", joined)
	}
}

// TestFABExtendedLabelRoundTrips: fab.SetLabel(text) round-trips through the
// extendedLabel special prop and applies onto the live widget.
func TestFABExtendedLabelRoundTrips(t *testing.T) {
	call := parseCtorCall(t, `inputs.NewFAB("fab", "")`)
	_, props, drops, err := ParseWithDrops("*inputs.FAB", call, []SetterCall{setterCall(t, "SetLabel", `"Compose"`, false)})
	if err != nil {
		t.Fatalf("ParseWithDrops: %v", err)
	}
	if len(drops) != 0 {
		t.Fatalf("drops = %+v, want none", drops)
	}
	if props["extendedLabel"] != "Compose" {
		t.Fatalf("extendedLabel = %#v, want Compose", props["extendedLabel"])
	}
	w := Construct("*inputs.FAB", "fab", props)
	fab, ok := w.(*inputs.FAB)
	if !ok {
		t.Fatalf("Construct returned %T, want *inputs.FAB", w)
	}
	if fab.ExtendedLabel() != "Compose" {
		t.Errorf("live ExtendedLabel = %q, want Compose", fab.ExtendedLabel())
	}
	lines, _, _ := Emit("*inputs.FAB", "fab", "fab", props)
	if joined := strings.Join(lines, "\n"); !strings.Contains(joined, `fab.SetLabel("Compose")`) {
		t.Errorf("emitted source lost the extended label:\n%s", joined)
	}
}

// TestNonLiteralSetterArgsStayUnknownCalls: a setter alias with a
// non-literal argument stays a carried unknown call — only literals are
// modelled. SetFontWeight, SetFontSizeRem and SetTabBadge stay
// carried unknown calls too: the font setters are raw type-size setters (a design question), and SetTabBadge
// takes a widget.
func TestNonLiteralSetterArgsStayUnknownCalls(t *testing.T) {
	for _, tc := range []struct {
		typeName string
		ctor     string
		name     string
		args     []string
		reason   DropReason
	}{
		{"*inputs.ProgressBar", `inputs.NewProgressBar("bar")`, "SetValue", []string{"someVar"}, DropBadValue},
		{"*inputs.Badge", `inputs.NewBadge("badge")`, "SetCount", []string{"n"}, DropBadValue},
		{"*inputs.FAB", `inputs.NewFAB("fab", "")`, "SetLabel", []string{"label"}, ""},
		{"*inputs.Label", `inputs.NewLabel("l", "Hi")`, "SetFontWeight", []string{"700"}, ""},
		{"*inputs.Label", `inputs.NewLabel("l", "Hi")`, "SetFontSizeRem", []string{"1.5"}, ""},
		{"*inputs.TabView", `inputs.NewTabView("tabs")`, "SetTabBadge", []string{"0", "badge"}, ""},
	} {
		call := parseCtorCall(t, tc.ctor)
		var argExprs []ast.Expr
		for _, a := range tc.args {
			e, err := parser.ParseExpr(a)
			if err != nil {
				t.Fatalf("parse %q: %v", a, err)
			}
			argExprs = append(argExprs, e)
		}
		_, _, drops, err := ParseWithDrops(tc.typeName, call, []SetterCall{{Name: tc.name, Args: argExprs}})
		if err != nil {
			t.Fatalf("%s %s: ParseWithDrops: %v", tc.typeName, tc.name, err)
		}
		if len(drops) != 1 {
			t.Fatalf("%s %s: drops = %+v, want exactly the unknown call", tc.typeName, tc.name, drops)
		}
		want := tc.reason
		if want == "" {
			want = DropUnknownCall
		}
		if drops[0].Reason != want {
			t.Errorf("%s %s: drop reason = %q, want %q", tc.typeName, tc.name, drops[0].Reason, want)
		}
	}
}

// TestSetTextLiteralReadsAsText: a literal SetText is the Text prop.
func TestSetTextLiteralReadsAsText(t *testing.T) {
	call := parseCtorCall(t, `inputs.NewButton("b", "Hi")`)
	e, err := parser.ParseExpr(`"Yo"`)
	if err != nil {
		t.Fatal(err)
	}
	_, props, drops, err := ParseWithDrops("*inputs.Button", call, []SetterCall{{Name: "SetText", Args: []ast.Expr{e}}})
	if err != nil {
		t.Fatal(err)
	}
	if len(drops) != 0 {
		t.Fatalf("drops = %+v, want none", drops)
	}
	if props["Text"] != "Yo" {
		t.Errorf("Text = %v, want Yo", props["Text"])
	}
}

func readSetterCall(t *testing.T, typeName, ctor, name, arg string) (map[string]interface{}, []Drop) {
	t.Helper()
	e, err := parser.ParseExpr(arg)
	if err != nil {
		t.Fatalf("parse %q: %v", arg, err)
	}
	_, props, drops, err := ParseWithDrops(typeName, parseCtorCall(t, ctor), []SetterCall{{Name: name, Args: []ast.Expr{e}}})
	if err != nil {
		t.Fatal(err)
	}
	return props, drops
}

// TestSetterCallReadsAsItsField: x.SetF(v) on a field with a public form
// reads into prop F without a drop.
func TestSetterCallReadsAsItsField(t *testing.T) {
	for _, tc := range []struct {
		name, arg, prop string
		want            interface{}
	}{
		{"SetSize", "theme.ButtonSizeSmall", "Size", "ButtonSizeSmall"},
		{"SetIconSize", "16", "IconSize", 16},
		{"SetFlat", "true", "Flat", true},
		{"SetEnabled", "false", "Enabled", false},
	} {
		props, drops := readSetterCall(t, "*inputs.Button", `inputs.NewButton("b", "Hi")`, tc.name, tc.arg)
		if len(drops) != 0 {
			t.Errorf("%s: drops = %+v", tc.name, drops)
		}
		if props[tc.prop] != tc.want {
			t.Errorf("%s: props[%s] = %#v, want %#v", tc.name, tc.prop, props[tc.prop], tc.want)
		}
	}
}

// TestFieldAssignStillReads: the assignment spelling reads to the same prop.
func TestFieldAssignStillReads(t *testing.T) {
	call := parseCtorCall(t, `inputs.NewButton("b", "Hi")`)
	e, err := parser.ParseExpr(`theme.ButtonSizeSmall`)
	if err != nil {
		t.Fatal(err)
	}
	_, props, drops, err := ParseWithDrops("*inputs.Button", call, []SetterCall{{Name: "Size", Args: []ast.Expr{e}, IsAssign: true}})
	if err != nil {
		t.Fatal(err)
	}
	if len(drops) != 0 || props["Size"] != "ButtonSizeSmall" {
		t.Errorf("drops=%+v Size=%#v", drops, props["Size"])
	}
}

// TestFieldWithSetterIsWrittenAsSetter: the writer spells the setter call.
func TestFieldWithSetterIsWrittenAsSetter(t *testing.T) {
	lines, _, _ := Emit("*inputs.Button", "b", "b", map[string]interface{}{"Size": "ButtonSizeSmall"})
	joined := strings.Join(lines, "\n")
	if !strings.Contains(joined, "b.SetSize(theme.ButtonSizeSmall)") || strings.Contains(joined, ".Size =") {
		t.Errorf("emitted:\n%s", joined)
	}
}

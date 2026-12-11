package goread

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
)

// toolbarPolicyGo: a Toolbar with two group sections carrying fold
// policy — a pinned head and a compacting toggle rail. The goread +
// gowrite passes should preserve the per-section policy on round-trip,
// riding on the section nodes (like Stepper's stepLabel), never on the bar.
const toolbarPolicyGo = `package main

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/layout"
)

func (rt *Rt) Build() {
	rt.SetLayout(layout.NewVerticalLayout(0))
	tb := inputs.NewToolbar("tb")
	rt.AddChild(tb)
	head := inputs.NewButtonGroup("tb-head", theme.ButtonText)
	tb.AddChild(head)
	tb.SetSectionPriority(head, -1)
	rail := inputs.NewButtonGroup("tb-rail", theme.ButtonText)
	tb.AddChild(rail)
	tb.SetSectionPriority(rail, 0)
	tb.SetSectionCollapse(rail, inputs.ToolbarCollapseCompact)
}

func openSettings() {}
`

func TestParseSource_ToolbarPolicy_ReadsSectionProps(t *testing.T) {
	doc, err := ParseSource("rt.glimmer.go", []byte(toolbarPolicyGo), catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	if len(doc.Root.Children) == 0 {
		t.Fatalf("expected one child on root, got 0")
	}
	tb := doc.Root.Children[0]
	if tb.Type != "Toolbar" {
		t.Fatalf("expected Toolbar, got %s", tb.Type)
	}
	if len(tb.Children) != 2 {
		t.Fatalf("expected 2 sections, got %d", len(tb.Children))
	}
	head, rail := tb.Children[0], tb.Children[1]
	if got := intProp(head.Props["toolbarPriority"]); got != -1 {
		t.Errorf("head toolbarPriority = %d, want -1 (pinned)", got)
	}
	if _, ok := head.Props["toolbarCollapse"]; ok {
		t.Errorf("head carries toolbarCollapse (unset must stay absent, the model default stands)")
	}
	if got := intProp(rail.Props["toolbarPriority"]); got != 0 {
		t.Errorf("rail toolbarPriority = %d, want 0", got)
	}
	if got, _ := rail.Props["toolbarCollapse"].(string); got != "compact" {
		t.Errorf("rail toolbarCollapse = %q, want compact", got)
	}
}

// intProp coerces the common numeric prop shapes (parse stores int,
// JSON reloads float64).
func intProp(v interface{}) int {
	switch n := v.(type) {
	case int:
		return n
	case int64:
		return int(n)
	case float64:
		return int(n)
	}
	return 999999
}

func TestParseSource_ToolbarPolicy_RoundtripsViaGowrite(t *testing.T) {
	doc, err := ParseSource("rt.glimmer.go", []byte(toolbarPolicyGo), catalog.New())
	if err != nil {
		t.Fatalf("ParseSource: %v", err)
	}
	got := string(writeViaCatalog(t, doc))
	// gowrite renames vars (tb_head, tb_rail); the policy lines must
	// follow each section's AddChild in bar order.
	for _, line := range []string{
		`tb.SetSectionPriority(tb_head, -1)`,
		`tb.SetSectionPriority(tb_rail, 0)`,
		`tb.SetSectionCollapse(tb_rail, inputs.ToolbarCollapseCompact)`,
	} {
		if !strings.Contains(got, line) {
			t.Errorf("emitted source missing line %q\n--- emitted ---\n%s", line, got)
		}
	}
}

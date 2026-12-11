package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestRuleActionCell_ButtonIDs pins the card's button ids for 3- and
// 4-button specs: one icon button per spec, in spec order with
// cluster-scoped ids, each firing its own handler. The card stamps the
// buttons through Container.SetSource over the specs.
func TestRuleActionCell_ButtonIDs(t *testing.T) {
	var fired []string
	mk := func(name string) func() { return func() { fired = append(fired, name) } }
	c := NewRuleActionCell("vr-rule-0-actions", []RuleActionSpec{
		{Suffix: "up", Icon: "arrow-up", OnClick: mk("up")},
		{Suffix: "down", Icon: "arrow-down", OnClick: mk("down")},
		{Suffix: "del", Icon: "delete", OnClick: mk("del")},
	})
	kids := c.Children()
	if len(kids) != 3 {
		t.Fatalf("cluster children = %d, want one button per spec", len(kids))
	}
	for i, suffix := range []string{"up", "down", "del"} {
		b, ok := kids[i].(*inputs.Button)
		if !ok {
			t.Fatalf("child %d is %T, want *inputs.Button", i, kids[i])
		}
		if b.ID() != "vr-rule-0-actions-"+suffix {
			t.Errorf("child %d id = %q, want the cluster-scoped button id", i, b.ID())
		}
		if core.FindByID(c, "vr-rule-0-actions-"+suffix) == nil {
			t.Errorf("button %q not findable under the cluster", suffix)
		}
	}
	for _, suffix := range []string{"up", "down", "del"} {
		b, _ := core.FindByID(c, "vr-rule-0-actions-"+suffix).(*inputs.Button)
		if b == nil {
			t.Fatalf("button %q missing", suffix)
		}
		b.TriggerClick()
	}
	if len(fired) != 3 || fired[0] != "up" || fired[1] != "down" || fired[2] != "del" {
		t.Errorf("fired = %v, want each button's own handler in order", fired)
	}

	var n int
	d := NewRuleActionCell("vr-desc-1-actions", []RuleActionSpec{
		{Suffix: "up", Icon: "arrow-up", OnClick: func() { n++ }},
		{Suffix: "down", Icon: "arrow-down", OnClick: func() { n++ }},
		{Suffix: "add", Icon: "add", OnClick: func() { n++ }},
		{Suffix: "del", Icon: "delete", OnClick: func() { n++ }},
	})
	if len(d.Children()) != 4 {
		t.Fatalf("cluster children = %d, want up/down/add/del", len(d.Children()))
	}
	add, _ := core.FindByID(d, "vr-desc-1-actions-add").(*inputs.Button)
	if add == nil {
		t.Fatal("add-override button missing")
	}
	add.TriggerClick()
	if n != 1 {
		t.Errorf("clicks = %d, want the add handler to fire", n)
	}
}

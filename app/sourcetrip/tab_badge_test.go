package sourcetrip

import (
	"go/ast"
	"go/token"
	"strconv"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/nodeops"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

// TestSourcetrip_TabBadgeCount: SetTabBadgeCount setter lines parse back
// into Props["tabBadges"], and the live apply (nodeops.ApplyTabsInOrder,
// the rebuild the canvas and preview share) shows the counts on the
// live TabView.
func TestSourcetrip_TabBadgeCount(t *testing.T) {
	mkInt := func(n int) ast.Expr { return &ast.BasicLit{Kind: token.INT, Value: strconv.Itoa(n)} }
	mkStr := func(s string) ast.Expr { return &ast.BasicLit{Kind: token.STRING, Value: strconv.Quote(s)} }
	ctor := &ast.CallExpr{
		Fun:  &ast.SelectorExpr{X: ast.NewIdent("inputs"), Sel: ast.NewIdent("NewTabView")},
		Args: []ast.Expr{mkStr("tv")},
	}
	setters := []SetterCall{
		{Name: "SetTabBadgeCount", Args: []ast.Expr{mkInt(0), mkInt(12)}},
		{Name: "SetTabBadgeCount", Args: []ast.Expr{mkInt(1), mkInt(3)}},
	}
	id, props, err := Parse("*inputs.TabView", ctor, setters)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	if id != "tv" {
		t.Errorf("id: got %q, want tv", id)
	}
	badges, _ := props["tabBadges"].([]interface{})
	if len(badges) != 2 || badges[0] != 12 || badges[1] != 3 {
		t.Fatalf("tabBadges: got %v, want [12 3]", props["tabBadges"])
	}

	// Live apply: rebuild a TabView from a node carrying those badges.
	node := &models.NodeJSON{
		Type: "TabView",
		ID:   "tv",
		Props: map[string]interface{}{
			"tabLabels": []interface{}{"Home", "Settings"},
			"tabBadges": badges,
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "tab0"},
			{Type: "Container", ID: "tab1"},
		},
	}
	live := inputs.NewTabView("tv")
	content := map[string]core.Widget{
		"tab0": core.NewBaseWidget("tab0"),
		"tab1": core.NewBaseWidget("tab1"),
	}
	nodeops.ApplyTabsInOrder(live, node, content, nil)
	if got := live.TabBadgeCount(0); got != 12 {
		t.Errorf("live TabBadgeCount(0) = %d, want 12", got)
	}
	if got := live.TabBadgeCount(1); got != 3 {
		t.Errorf("live TabBadgeCount(1) = %d, want 3", got)
	}
}

package gowrite

import (
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
)

// TestGowrite_TabBadgeCounts: tabBadges [12, 3] emit SetTabBadgeCount
// after each tab's lines, in rail order; zero counts emit nothing.
func TestGowrite_TabBadgeCounts(t *testing.T) {
	doc := models.New()
	doc.Root.Props = map[string]interface{}{"layout": "Vertical"}
	doc.AddChild("root", models.NodeJSON{
		Type: "TabView",
		ID:   "tv1",
		Props: map[string]interface{}{
			"tabLabels": []interface{}{"Home", "Settings"},
			"tabBadges": []interface{}{12, 3},
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "tab0", Props: map[string]interface{}{"layout": "Vertical"}},
			{Type: "Container", ID: "tab1", Props: map[string]interface{}{"layout": "Vertical"}},
		},
	})
	src, err := EmitFile(catalog.New(), doc, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	got := string(src)
	i0 := strings.Index(got, "tv1.SetTabBadgeCount(0, 12)")
	i1 := strings.Index(got, "tv1.SetTabBadgeCount(1, 3)")
	if i0 < 0 || i1 < 0 {
		t.Fatalf("expected SetTabBadgeCount lines in emitted source:\n%s", got)
	}
	if i0 > i1 {
		t.Errorf("badge lines out of rail order:\n%s", got)
	}
	home := strings.Index(got, `tv1.AddTab("Home"`)
	if home < 0 || home > i0 {
		t.Errorf("badge 0 must follow its tab's AddTab line:\n%s", got)
	}

	// All-zero counts emit nothing.
	doc2 := models.New()
	doc2.Root.Props = map[string]interface{}{"layout": "Vertical"}
	doc2.AddChild("root", models.NodeJSON{
		Type: "TabView",
		ID:   "tv1",
		Props: map[string]interface{}{
			"tabLabels": []interface{}{"Home"},
			"tabBadges": []interface{}{0},
		},
		Children: []models.NodeJSON{
			{Type: "Container", ID: "tab0", Props: map[string]interface{}{"layout": "Vertical"}},
		},
	})
	src2, err := EmitFile(catalog.New(), doc2, "main", "Page")
	if err != nil {
		t.Fatalf("EmitFile: %v", err)
	}
	if strings.Contains(string(src2), "SetTabBadgeCount") {
		t.Errorf("zero badge must emit nothing:\n%s", src2)
	}
}

// TestGowrite_StepperCompletedThrough: Props["CompletedThrough"] emits
// SetCompletedThrough(n); 0 (or absent) emits nothing.
func TestGowrite_StepperCompletedThrough(t *testing.T) {
	emit := func(props map[string]interface{}) string {
		doc := models.New()
		doc.Root.Props = map[string]interface{}{"layout": "Vertical"}
		doc.AddChild("root", models.NodeJSON{
			Type:     "Stepper",
			ID:       "st1",
			Props:    props,
			Children: []models.NodeJSON{{Type: "Container", ID: "s0", Props: map[string]interface{}{"layout": "Vertical", "stepLabel": "Account"}}},
		})
		src, err := EmitFile(catalog.New(), doc, "main", "Page")
		if err != nil {
			t.Fatalf("EmitFile: %v", err)
		}
		return string(src)
	}
	if got := emit(map[string]interface{}{"CompletedThrough": 2}); !strings.Contains(got, "st1.SetCompletedThrough(2)") {
		t.Errorf("expected SetCompletedThrough(2):\n%s", got)
	}
	if got := emit(map[string]interface{}{"CompletedThrough": 0}); strings.Contains(got, "SetCompletedThrough") {
		t.Errorf("CompletedThrough 0 must emit nothing:\n%s", got)
	}
	if got := emit(map[string]interface{}{}); strings.Contains(got, "SetCompletedThrough") {
		t.Errorf("absent CompletedThrough must emit nothing:\n%s", got)
	}
}

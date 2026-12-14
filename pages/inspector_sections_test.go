package pages

import (
	"slices"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

// rowKeys lists the rows' keys as strings, for key assertions.
func rowKeys(rows []inputs.PropertyRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = string(r.Key)
	}
	return out
}

// TestInspectorSectionsFollowSelection confirms inspectorSectionsFor fills
// only the sections the selection calls for: a Button gets its click functions,
// a tab entry the tab header, a stepper step the step header, an editor its
// content — and every selection gets the print section and the synthetic-edit
// hook, while widget types with synthetic props serve their rows.
func TestInspectorSectionsFollowSelection(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	onChange := func() {}

	// A Button: click functions + print, no header/content/synthetic sections.
	button := &models.NodeJSON{Type: "Button", ID: "b", Props: map[string]interface{}{"onClick": []interface{}{"save"}}}
	sec := inspectorSectionsFor(nil, nil, button, nil, nil, nil, onChange, nil)
	if sec.OnClick == nil {
		t.Error("Button selection should fill the OnClick section")
	}
	if sec.Print == nil {
		t.Error("Print section should fill for every selection")
	}
	if sec.TabHeader != nil || sec.StepHeader != nil || sec.Content != nil || len(sec.Synthetic) != 0 {
		t.Error("Button selection should leave the header/content/synthetic sections empty")
	}
	if sec.SyntheticEdit == nil {
		t.Error("SyntheticEdit should always be installed")
	}

	// A tab entry of a TabView: the tab-header section fills.
	parent := &models.NodeJSON{
		Type:     "TabView",
		ID:       "tv",
		Children: []models.NodeJSON{{Type: "Container", ID: "tab0"}},
	}
	tab := &models.NodeJSON{Type: "Container", ID: "tab0"}
	sec = inspectorSectionsFor(nil, nil, tab, parent, nil, nil, onChange, nil)
	if sec.TabHeader == nil {
		t.Error("tab entry should fill the TabHeader section")
	}
	if sec.OnClick != nil {
		t.Error("tab entry should not fill OnClick")
	}

	// A stepper step: the step-header section fills.
	sparent := &models.NodeJSON{
		Type:     "Stepper",
		ID:       "st",
		Children: []models.NodeJSON{{Type: "Container", ID: "s0", Props: map[string]interface{}{"stepLabel": "Account"}}},
	}
	step := &models.NodeJSON{Type: "Container", ID: "s0", Props: map[string]interface{}{"stepLabel": "Account"}}
	sec = inspectorSectionsFor(nil, nil, step, sparent, nil, nil, onChange, nil)
	if sec.StepHeader == nil {
		t.Error("stepper step should fill the StepHeader section")
	}

	// An editor: the content section fills.
	ed := &models.NodeJSON{Type: "Editor", ID: "e", Props: map[string]interface{}{"Source": "package main"}}
	sec = inspectorSectionsFor(nil, nil, ed, nil, nil, nil, onChange, nil)
	if sec.Content == nil {
		t.Error("Editor selection should fill the Content section")
	}

	// Widget types with synthetic props serve their rows.
	stack := &models.NodeJSON{Type: "StackedWidget", ID: "sw", Props: map[string]interface{}{"active": 2}}
	sec = inspectorSectionsFor(nil, nil, stack, nil, nil, nil, onChange, nil)
	if keys := rowKeys(sec.Synthetic); !slices.Contains(keys, "syn:active") {
		t.Errorf("StackedWidget rows = %v, want syn:active", keys)
	}
	explorer := &models.NodeJSON{Type: "FileExplorer", ID: "fe"}
	sec = inspectorSectionsFor(nil, nil, explorer, nil, nil, nil, onChange, nil)
	if keys := rowKeys(sec.Synthetic); !slices.Contains(keys, "syn:root") {
		t.Errorf("FileExplorer rows = %v, want syn:root", keys)
	}
	container := &models.NodeJSON{Type: "Container", ID: "c"}
	sec = inspectorSectionsFor(nil, nil, container, nil, nil, nil, onChange, nil)
	if keys := rowKeys(sec.Synthetic); !slices.Contains(keys, "syn:scroll") {
		t.Errorf("Container rows = %v, want syn:scroll", keys)
	}
}

// TestSyntheticEditsWriteProps confirms applySyntheticEdit writes each
// synthetic row's edit back to the node the way the old hand-composed controls
// did: an int prop, a text prop (cleared when emptied), the scroll name mapped
// onto the OverflowX / OverflowY pair, and the splitter's float props — with
// onChange firing only for edits that actually write.
func TestSyntheticEditsWriteProps(t *testing.T) {
	prev := theme.Active()
	theme.SetTheme(themes.Light())
	t.Cleanup(func() { theme.SetTheme(prev) })

	// StackedWidget: the active row writes the int prop.
	stack := &models.NodeJSON{Type: "StackedWidget", Props: map[string]interface{}{}}
	changed := 0
	applySyntheticEdit(stack, inputs.PropertyEdited{Key: "syn:active", Field: "active", Value: 3}, func() { changed++ })
	if got, _ := stack.Props["active"].(int); got != 3 {
		t.Errorf("active prop = %v, want 3", stack.Props["active"])
	}

	// FileExplorer: a set root writes the prop, an empty root clears it.
	fe := &models.NodeJSON{Type: "FileExplorer", Props: map[string]interface{}{"root": "src"}}
	applySyntheticEdit(fe, inputs.PropertyEdited{Key: "syn:root", Field: "root", Value: "lib"}, func() { changed++ })
	if got, _ := fe.Props["root"].(string); got != "lib" {
		t.Errorf("root prop = %v, want lib", fe.Props["root"])
	}
	applySyntheticEdit(fe, inputs.PropertyEdited{Key: "syn:root", Field: "root", Value: ""}, func() { changed++ })
	if _, ok := fe.Props["root"]; ok {
		t.Errorf("empty root should clear the prop, got %v", fe.Props["root"])
	}

	// Container: the scroll row maps its picked name to the overflow pair.
	c := &models.NodeJSON{Type: "Container", Props: map[string]interface{}{}}
	applySyntheticEdit(c, inputs.PropertyEdited{Key: "syn:scroll", Field: "Scroll", Value: "Vertical"}, func() { changed++ })
	if got, _ := c.Props["OverflowY"].(string); got != "OverflowAuto" {
		t.Errorf("OverflowY = %v, want OverflowAuto", c.Props["OverflowY"])
	}
	if _, ok := c.Props["OverflowX"]; ok {
		t.Errorf("OverflowX should stay unset for Vertical, got %v", c.Props["OverflowX"])
	}

	// Splitter: the split and handle rows write their float props.
	sp := &models.NodeJSON{Type: "Splitter", Props: map[string]interface{}{}}
	applySyntheticEdit(sp, inputs.PropertyEdited{Key: "syn:split", Field: "Ratio", Value: 0.7}, func() { changed++ })
	applySyntheticEdit(sp, inputs.PropertyEdited{Key: "syn:handle", Field: "HandleMult", Value: 3.0}, func() { changed++ })
	if got, _ := sp.Props["Ratio"].(float64); got != 0.7 {
		t.Errorf("Ratio = %v, want 0.7", sp.Props["Ratio"])
	}
	if got, _ := sp.Props["HandleMult"].(float64); got != 3.0 {
		t.Errorf("HandleMult = %v, want 3", sp.Props["HandleMult"])
	}
	if changed != 6 {
		t.Errorf("onChange fired %d times, want 6 (one per successful write)", changed)
	}

	// An unknown key or an undecodable value writes nothing and fires nothing.
	before := len(sp.Props)
	applySyntheticEdit(sp, inputs.PropertyEdited{Key: "syn:nope", Value: 1}, func() { t.Error("unknown key should not fire") })
	applySyntheticEdit(sp, inputs.PropertyEdited{Key: "syn:split", Value: "not a float"}, func() { t.Error("undecodable value should not fire") })
	if len(sp.Props) != before {
		t.Error("invalid edits should write nothing")
	}
}

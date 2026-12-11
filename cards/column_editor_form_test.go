package cards

import (
	"reflect"
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func editorVisible(f *ColumnEditorForm, id string) bool {
	w := core.FindByID(f, id)
	return w != nil && w.Base().IsVisible()
}

func TestColumnEditorFormShowsRowsPerKind(t *testing.T) {
	all := []string{"NoEditorCaption", "OptionsCard", "NumberCard", "MessageInput", "RequiredBox"}
	cases := []struct {
		name string
		e    inputs.CellEditor
		want map[string]bool
	}{
		{"None", inputs.CellEditor{}, map[string]bool{"NoEditorCaption": true}},
		{"Number", inputs.CellEditor{Kind: inputs.EditNumber}, map[string]bool{"NumberCard": true, "MessageInput": true, "RequiredBox": true}},
		{"Choice", inputs.CellEditor{Kind: inputs.EditChoice}, map[string]bool{"OptionsCard": true, "MessageInput": true, "RequiredBox": true}},
		{"Checkbox", inputs.CellEditor{Kind: inputs.EditBool}, map[string]bool{}},
	}
	for _, c := range cases {
		f := NewColumnEditorForm("column-editor-form")
		f.SetEditor(c.e)
		for _, id := range all {
			if got := editorVisible(f, id); got != c.want[id] {
				t.Errorf("%s: %s visible = %v, want %v", c.name, id, got, c.want[id])
			}
		}
	}
}

func TestColumnEditorFormEmitsEditor(t *testing.T) {
	f := NewColumnEditorForm("column-editor-form")
	var got []inputs.CellEditor
	f.SubscribeChanged(func(e inputs.CellEditor) { got = append(got, e) })
	f.SetEditor(inputs.CellEditor{Kind: inputs.EditNumber})
	if len(got) != 0 {
		t.Fatalf("seeding emitted %v", got)
	}
	f.minIn.SetText("1")
	f.maxIn.SetText("")
	last := got[len(got)-1]
	if last.Min != 1 || !last.HasMin || last.HasMax || last.Kind != inputs.EditNumber {
		t.Errorf("emitted %+v, want Min 1 HasMin, no Max", last)
	}
	f.PickKind(int(inputs.EditChoice))
	f.setOptions([]string{"Widget A"})
	if o := got[len(got)-1].Options; len(o) != 1 || o[0] != "Widget A" {
		t.Errorf("options = %v", o)
	}
	f.PickKind(0)
	if got[len(got)-1].Kind != inputs.EditNone || !reflect.DeepEqual(got[len(got)-1], inputs.CellEditor{}) {
		t.Errorf("None emitted %+v, want zero", got[len(got)-1])
	}
}

func TestColumnEditorFormMessagePreview(t *testing.T) {
	f := NewColumnEditorForm("column-editor-form")
	f.SetEditor(inputs.CellEditor{Kind: inputs.EditNumber, Min: 1, HasMin: true})
	if got := f.message.Placeholder(); got != "Must be at least 1" {
		t.Errorf("placeholder = %q", got)
	}
}

func TestColumnEditorFormNoSourceSwitch(t *testing.T) {
	f := NewColumnEditorForm("column-editor-form")
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if g, ok := w.(*inputs.ButtonGroup); ok {
			t.Errorf("unexpected ButtonGroup %s", g.Base().ID())
		}
		if l, ok := w.(*inputs.Label); ok && l.Text == "Data source" {
			t.Error("Data source label drawn")
		}
		for _, c := range w.Children() {
			walk(c)
		}
	}
	walk(f)
}

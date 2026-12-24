package datasetio

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
)

func TestEmitBindData_FuncSourceContainerStampsTemplate(t *testing.T) {
	types := map[string]string{"lanes": "Container", "title": "TextInput", "rm": "Button"}
	datasets := []models.Dataset{{
		Name:         "lanes",
		Target:       "lanes",
		SourceFunc:   &models.FuncSource{Recv: "BoardBindPanel", Name: "LanesSource"},
		ItemBindings: []models.RecordFieldBinding{{Target: "title", Column: "title", Field: "Text"}},
	}}
	got, err := EmitBindData(datasets, containerContextWithTemplate(types))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	if !strings.Contains(got, "lanes.SetSource(p.LanesSource(), func() (core.Widget, func(data.Row)) {") {
		t.Errorf("want stamped-template SetSource:\n%s", got)
	}
	if !strings.Contains(got, "acc := title") {
		t.Errorf("want template construction from context emitter:\n%s", got)
	}
	for _, absent := range []string{"range r.Cells", "gqlsource.NewFromDataset", ".Watch("} {
		if strings.Contains(got, absent) {
			t.Errorf("must not contain %q:\n%s", absent, got)
		}
	}
}

func TestEmitBindData_FuncSourceContainerWires(t *testing.T) {
	types := map[string]string{"lanes": "Container", "title": "TextInput", "rm": "Button"}
	bc := containerContextWithTemplate(types)
	bc.EmitItemWires = func(ds models.Dataset) (string, error) {
		return "\t\trm.SubscribeClicked(func() { p.RemoveLane(string(rowData.Key)) })\n", nil
	}
	datasets := []models.Dataset{{
		Name:         "lanes",
		Target:       "lanes",
		SourceFunc:   &models.FuncSource{Recv: "BoardBindPanel", Name: "LanesSource"},
		ItemBindings: []models.RecordFieldBinding{{Target: "title", Column: "title", Field: "Text"}},
		ItemWires:    []models.ItemWire{{Sender: "rm", Signal: "Clicked", Method: "RemoveLane", PassKey: true}},
	}}
	got, err := EmitBindData(datasets, bc)
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	for _, want := range []string{
		"var rowData data.Row",
		"rowData = r; innerUpdate(r)",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q:\n%s", want, got)
		}
	}
}

func TestEmitBindData_FuncSourceContainerWithoutBindingsKeepsCells(t *testing.T) {
	types := map[string]string{"lanes": "Container"}
	datasets := []models.Dataset{{
		Name:       "lanes",
		Target:     "lanes",
		SourceFunc: &models.FuncSource{Recv: "BoardBindPanel", Name: "LanesSource"},
	}}
	got, err := EmitBindData(datasets, containerContextWithTemplate(types))
	if err != nil {
		t.Fatalf("EmitBindData: %v", err)
	}
	parseBody(t, got)
	if !strings.Contains(got, "range r.Cells") {
		t.Errorf("want legacy cells form:\n%s", got)
	}
}

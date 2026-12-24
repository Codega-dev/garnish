package pages

import (
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

func TestColumnFuncArgsStampRows(t *testing.T) {
	seedDataFuncs()
	doc := tableBindingDoc()
	doc.Datasets[0].Columns = []models.ColumnBinding{{Field: "title"}}
	committed := 0
	ct, _ := computedTestContext(doc, &committed)
	ct.addComputedColumn()

	ds := datasetForTarget(doc, "grid")

	// two arguments
	ds.Columns[1].Func = &models.FuncCall{Func: "dcPair", Args: []string{"", ""}}
	ct.openColumnFunc(1, ct)
	pop := ct.displayPopover
	if pop == nil {
		t.Fatal("popover not shown")
	}
	argsBox, _ := core.FindByID(pop, "colfunc-args").(*inputs.Container)
	if argsBox == nil {
		t.Fatal("colfunc-args missing")
	}
	var ids []string
	for _, c := range argsBox.Children() {
		ids = append(ids, c.ID())
	}
	if len(ids) != 2 || ids[0] != "colfunc-argrow0" || ids[1] != "colfunc-argrow1" {
		t.Fatalf("args rows = %v, want [colfunc-argrow0 colfunc-argrow1]", ids)
	}
	for _, id := range ids {
		row := core.FindByID(pop, id)
		if row == nil {
			t.Fatalf("row %s missing", id)
		}
		var kids []string
		for _, c := range row.Children() {
			kids = append(kids, c.ID())
		}
		want0 := id + "-name"
		want1 := id + "-pick"
		if len(kids) != 2 || kids[0] != want0 || kids[1] != want1 {
			t.Errorf("row %s children = %v, want [%s %s]", id, kids, want0, want1)
		}
	}
	row0, _ := core.FindByID(pop, "colfunc-argrow0").(*inputs.Container)
	_ = row0
	// names equal argument types
	if lbl, _ := core.FindByID(pop, "colfunc-argrow0-name").(*inputs.Label); lbl == nil || lbl.Text != "string" {
		t.Errorf("arg0 name = %v, want string", lbl)
	}
	if lbl, _ := core.FindByID(pop, "colfunc-argrow1-name").(*inputs.Label); lbl == nil || lbl.Text != "string" {
		t.Errorf("arg1 name = %v, want string", lbl)
	}
	// choosing an option in pick stores it
	pick1, _ := core.FindByID(pop, "colfunc-argrow1-pick").(*inputs.ComboBox)
	if pick1 == nil {
		t.Fatal("pick1 missing")
	}
	opts := pick1.Options()
	if len(opts) == 0 {
		t.Fatal("no options")
	}
	// set selected to "count" if present
	found := -1
	for i, o := range opts {
		if o == "count" {
			found = i
		}
	}
	if found < 0 {
		t.Fatalf("count not in options %v", opts)
	}
	pick1.Selected = found
	ct.setColumnFuncArg(1, 1, opts[found])
	if ds.Columns[1].Func.Args[1] != "count" {
		t.Errorf("stored arg1 = %q, want count", ds.Columns[1].Func.Args[1])
	}

	// one argument
	ds.Columns[1].Func = &models.FuncCall{Func: "dcShout", Args: []string{""}}
	ct.openColumnFunc(1, ct)
	pop = ct.displayPopover
	argsBox, _ = core.FindByID(pop, "colfunc-args").(*inputs.Container)
	var ids2 []string
	for _, c := range argsBox.Children() {
		ids2 = append(ids2, c.ID())
	}
	if len(ids2) != 1 || ids2[0] != "colfunc-argrow0" {
		t.Fatalf("one-arg rows = %v, want [colfunc-argrow0]", ids2)
	}

	// stored-only entry
	ds.Columns[1].Func = &models.FuncCall{Func: "ghost", Args: []string{}}
	ct.openColumnFunc(1, ct)
	pop = ct.displayPopover
	argsBox, _ = core.FindByID(pop, "colfunc-args").(*inputs.Container)
	var ids3 []string
	for _, c := range argsBox.Children() {
		ids3 = append(ids3, c.ID())
	}
	if len(ids3) != 0 {
		t.Fatalf("stored-only rows = %v, want none", ids3)
	}
	note, _ := core.FindByID(pop, "colfunc-note").(*inputs.Label)
	if note == nil || note.Text == "" {
		t.Errorf("note text = %q, want set", note.Text)
	}
}

func noteText(l *inputs.Label) string {
	if l == nil {
		return ""
	}
	return l.Text
}

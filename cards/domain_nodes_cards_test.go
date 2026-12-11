package cards

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/uml"
)

// rowKids lists a rows host's children as relative id suffixes: each
// stamped row as its row-relative child ids, the trailing adder as "add".
// Stamped row ids carry a never-reused sequence mint, so the test pins
// structure (which children, in which order), not absolute ids.
func rowKids(t *testing.T, host core.Widget, rowPrefix, addID string) []string {
	t.Helper()
	rel := func(id, parent string) string { return strings.TrimPrefix(id, parent+"_") }
	var out []string
	for _, row := range host.Children() {
		id := row.ID()
		if id == addID {
			out = append(out, "add")
			continue
		}
		if !strings.HasPrefix(id, rowPrefix) {
			t.Fatalf("rows host child %q not under %q", id, rowPrefix)
		}
		// Function rows stamp the editable label itself (its inner
		// label/input are the label's own business, not row structure).
		if _, ok := row.(*uml.EditableLabel); ok {
			out = append(out, "name")
			continue
		}
		if len(row.Children()) == 0 {
			t.Fatalf("stamped row %q has no children", id)
		}
		var kids []string
		for _, ch := range row.Children() {
			cid := ch.ID()
			if strings.HasSuffix(cid, "_center") {
				var center []string
				for _, gch := range ch.Children() {
					center = append(center, rel(gch.ID(), id))
				}
				kids = append(kids, "center("+strings.Join(center, " ")+")")
				continue
			}
			kids = append(kids, rel(cid, id))
		}
		out = append(out, strings.Join(kids, " "))
	}
	return out
}

func checkRows(t *testing.T, label string, host core.Widget, rowPrefix, addID string, want []string) {
	t.Helper()
	got := rowKids(t, host, rowPrefix, addID)
	if strings.Join(got, " | ") != strings.Join(want, " | ") {
		t.Fatalf("%s: rows host shows\n  %q\nwant\n  %q", label, got, want)
	}
}

func findHost(t *testing.T, w core.Widget, id string) *inputs.Container {
	t.Helper()
	h, ok := core.FindByID(w, id).(*inputs.Container)
	if !ok || h == nil {
		t.Fatalf("rows host %s not found, got %T", id, core.FindByID(w, id))
	}
	return h
}

// TestDomainNodesBlob_StampedRowsFollowModel pins the stamped-rows contract:
// the fields, functions and subscribers hosts stamp one row per model
// entry with the row card's children, plus the trailing adder. Several
// entries stamp several rows, fewer stamp fewer, and none shows only
// the adders while the section chrome stays put.
func TestDomainNodesBlob_StampedRowsFollowModel(t *testing.T) {
	d := &models.BlobNode{
		NodeID: "B",
		Name:   "Blob",
		Fields: []models.TableField{
			{Name: "status", Type: "enum", EnumValues: []string{"a", "b"}},
			{Name: "id", Type: "int64"},
		},
		Functions:   []models.Function{{Name: "run"}, {Name: "stop"}},
		Subscribers: []models.Subscriber{{Name: "onChange", EventType: "insert"}, {Name: "onDelete", EventType: "delete"}},
	}
	c := NewDomainNodesBlob(d, CardCallbacks{})
	fields := findHost(t, c, "uml_card_B_body0")
	fns := findHost(t, c, "uml_card_B_body1")
	subs := findHost(t, c, "uml_card_B_body2")

	checkRows(t, "several fields", fields, "uml_B_frow", "uml_card_B-add-field", []string{
		"drag center(name type enum check desc) val del",
		"drag center(name type enum check desc) val del",
		"add",
	})
	checkRows(t, "several functions", fns, "uml_B_fnrow", "uml_card_B-add-function", []string{
		"name",
		"name",
		"add",
	})
	checkRows(t, "several subscribers", subs, "uml_B_subrow", "uml_card_B-add-subscriber", []string{
		"drag center(name desc) event del",
		"drag center(name desc) event del",
		"add",
	})

	d.Fields = d.Fields[:1]
	d.Functions = d.Functions[:1]
	d.Subscribers = d.Subscribers[1:]
	c.refresh()
	checkRows(t, "fewer fields", fields, "uml_B_frow", "uml_card_B-add-field", []string{
		"drag center(name type enum check desc) val del",
		"add",
	})
	checkRows(t, "fewer functions", fns, "uml_B_fnrow", "uml_card_B-add-function", []string{
		"name",
		"add",
	})
	checkRows(t, "fewer subscribers", subs, "uml_B_subrow", "uml_card_B-add-subscriber", []string{
		"drag center(name desc) event del",
		"add",
	})

	d.Fields = nil
	d.Functions = nil
	d.Subscribers = nil
	c.refresh()
	checkRows(t, "no fields", fields, "uml_B_frow", "uml_card_B-add-field", []string{"add"})
	checkRows(t, "no functions", fns, "uml_B_fnrow", "uml_card_B-add-function", []string{"add"})
	checkRows(t, "no subscribers", subs, "uml_B_subrow", "uml_card_B-add-subscriber", []string{"add"})

	// Section chrome stays put through every reseed.
	for _, id := range []string{
		"uml_card_B_hdr_text", "uml_card_B_hdr_del",
		"uml_card_B_sep0", "uml_card_B_title0", "uml_card_B_body0",
		"uml_card_B_sep1", "uml_card_B_title1", "uml_card_B_body1",
		"uml_card_B_sep2", "uml_card_B_title2", "uml_card_B_body2",
	} {
		if core.FindByID(c, id) == nil {
			t.Errorf("section chrome %s missing after reseeds", id)
		}
	}
}

// TestDomainNodesFile_StampedRowsFollowModel pins the file card's single
// fields section: rows stamp per metadata field with the trailing
// adder, and no functions/subscribers section is ever declared.
func TestDomainNodesFile_StampedRowsFollowModel(t *testing.T) {
	f := &models.File{
		NodeID: "F",
		Name:   "Avatar",
		Fields: []models.TableField{{Name: "id", Type: "int64"}, {Name: "url", Type: "string"}},
	}
	c := NewDomainNodesFile(f, CardCallbacks{})
	fields := findHost(t, c, "uml_card_F_body0")

	checkRows(t, "several fields", fields, "uml_F_frow", "uml_card_F-add-field", []string{
		"drag center(name type enum check desc) val del",
		"drag center(name type enum check desc) val del",
		"add",
	})

	f.Fields = f.Fields[:1]
	c.refresh()
	checkRows(t, "fewer fields", fields, "uml_F_frow", "uml_card_F-add-field", []string{
		"drag center(name type enum check desc) val del",
		"add",
	})

	f.Fields = nil
	c.refresh()
	checkRows(t, "no fields", fields, "uml_F_frow", "uml_card_F-add-field", []string{"add"})

	if core.FindByID(c, "uml_card_F_body1") != nil {
		t.Error("file card should not render a second section")
	}
}

// TestDomainNodesSeries_StampedRowsFollowModel pins the series card's three
// sections stamping alongside the model, like the blob card.
func TestDomainNodesSeries_StampedRowsFollowModel(t *testing.T) {
	s := &models.Series{
		NodeID:      "S",
		Name:        "Events",
		Fields:      []models.TableField{{Name: "ts", Type: "int64"}},
		Functions:   []models.Function{{Name: "rollup"}},
		Subscribers: []models.Subscriber{{Name: "onInsert", EventType: "insert"}},
	}
	c := NewDomainNodesSeries(s, CardCallbacks{})
	fields := findHost(t, c, "uml_card_S_body0")
	fns := findHost(t, c, "uml_card_S_body1")
	subs := findHost(t, c, "uml_card_S_body2")

	checkRows(t, "several fields", fields, "uml_S_frow", "uml_card_S-add-field", []string{
		"drag center(name type enum check desc) val del",
		"add",
	})
	checkRows(t, "several functions", fns, "uml_S_fnrow", "uml_card_S-add-function", []string{
		"name",
		"add",
	})
	checkRows(t, "several subscribers", subs, "uml_S_subrow", "uml_card_S-add-subscriber", []string{
		"drag center(name desc) event del",
		"add",
	})

	s.Fields = nil
	s.Functions = nil
	s.Subscribers = nil
	c.refresh()
	checkRows(t, "no fields", fields, "uml_S_frow", "uml_card_S-add-field", []string{"add"})
	checkRows(t, "no functions", fns, "uml_S_fnrow", "uml_card_S-add-function", []string{"add"})
	checkRows(t, "no subscribers", subs, "uml_S_subrow", "uml_card_S-add-subscriber", []string{"add"})
}

// TestDomainCards_HeaderIsEditable verifies the header swaps to a text
// input on click and writes back to the model on commit.
func TestDomainCards_HeaderIsEditable(t *testing.T) {
	d := &models.BlobNode{NodeID: "B", Name: "Blob"}
	var renamed string
	cb := CardCallbacks{OnRename: func(_, name string) { renamed = name }}
	c := NewDomainNodesBlob(d, cb)

	hdr, ok := core.FindByID(c, "uml_card_B_hdr_text").(*uml.EditableLabel)
	if !ok || hdr == nil {
		t.Fatalf("expected EditableLabel at uml_card_B_hdr_text, got %T", core.FindByID(c, "uml_card_B_hdr_text"))
	}
	commitEditableLabel(t, hdr, "Docs")
	if d.Name != "Docs" {
		t.Errorf("Name = %q after commit, want Docs", d.Name)
	}
	if renamed != "Docs" {
		t.Errorf("OnRename got %q, want Docs", renamed)
	}
}

// TestDomainCards_DeleteButton pins the "no dead controls" rule: the
// trailing delete affordance only appears when the card builder has a
// way to act on a request, and fires OnRequestDelete when clicked.
func TestDomainCards_DeleteButton(t *testing.T) {
	hidden := NewDomainNodesBlob(&models.BlobNode{NodeID: "B", Name: "Blob"}, CardCallbacks{})
	if got := core.FindByID(hidden, "uml_card_B_hdr_del"); got == nil {
		t.Fatal("delete button should be declared in Build")
	} else if btn, ok := got.(*inputs.Button); !ok {
		t.Fatalf("expected *inputs.Button at uml_card_B_hdr_del, got %T", got)
	} else if btn.IsVisible() {
		t.Error("delete button should be hidden when OnRequestDelete is nil")
	}

	var gotID, gotName string
	shown := NewDomainNodesFile(&models.File{NodeID: "F", Name: "Avatar"},
		CardCallbacks{OnRequestDelete: func(id, name string) { gotID, gotName = id, name }})
	btn, ok := core.FindByID(shown, "uml_card_F_hdr_del").(*inputs.Button)
	if !ok || btn == nil {
		t.Fatalf("expected *inputs.Button at uml_card_F_hdr_del, got %T", core.FindByID(shown, "uml_card_F_hdr_del"))
	}
	if !btn.IsVisible() {
		t.Error("delete button should be visible when OnRequestDelete is set")
	}
	btn.TriggerClick()
	if gotID != "F" || gotName != "Avatar" {
		t.Errorf("OnRequestDelete = (%q, %q), want (F Avatar)", gotID, gotName)
	}
}

// TestDomainNodesFieldRow_EnumVisibility pins the only conditional structure
// in the field row: the enum-values attribute shows for enum-typed
// fields and hides otherwise, toggling live when the type commits.
func TestDomainNodesFieldRow_EnumVisibility(t *testing.T) {
	f := &models.TableField{Name: "status", Type: "string"}
	row := NewDomainNodesFieldRow("row-enum")
	row.BindField(f, 0, CardCallbacks{}, nil, nil)
	if row.enum == nil {
		t.Fatal("enum attribute label missing")
	}
	if row.enum.IsVisible() {
		t.Error("enum row should hide for a string field")
	}
	row.typ.SetText("string")
	// Commit the type through the label's own edit path, the way a user
	// edit commits it.
	commitEditableLabel(t, row.typ, "enum")
	if !row.enum.IsVisible() {
		t.Error("enum row should show after committing type enum")
	}
}

package datasetio

import (
	"reflect"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

func TestRecordBinding_RoundTrip(t *testing.T) {
	rb := models.RecordBinding{
		Target: "detailDialog",
		Op:     ops.TableQuery{Field: "tickets"},
		Key:    models.RefContext("openTicketId", ""),
		Fields: []models.RecordFieldBinding{
			{Target: "titleInput", Column: "title"},
			{Target: "descInput", Column: "description"},
			{Target: "assigneeLabel", Column: "assignee.name"},
		},
		Refresh: models.RefreshOnEvent("ticketsEvents"),
	}

	src := "package p\nimport (\n\"example.com/garnish/app/models\"\n\"example.com/garnish/app/ops\"\n)\n" + EmitRecord(rb)

	got, err := ParseRecords("p.go", []byte(src))
	if err != nil {
		t.Fatalf("ParseRecords: %v\n--- emitted ---\n%s", err, src)
	}
	if len(got) != 1 {
		t.Fatalf("want 1 record binding, got %d", len(got))
	}
	if !reflect.DeepEqual(got[0], rb) {
		t.Errorf("round trip mismatch:\n got: %#v\nwant: %#v", got[0], rb)
	}
}
func TestRecordBinding_MasterSelectionKey(t *testing.T) {
	// A master-detail record scope keyed by a Tree's selected row.
	rb := models.RecordBinding{
		Target: "card",
		Op:     ops.TableQuery{Field: "persons"},
		Key:    models.RefWidget("peopleTree", "selectedRow"),
		Fields: []models.RecordFieldBinding{{Target: "nameField", Column: "name"}},
	}
	src := "package p\nimport (\n\"example.com/garnish/app/models\"\n\"example.com/garnish/app/ops\"\n)\n" + EmitRecord(rb)
	got, err := ParseRecords("p.go", []byte(src))
	if err != nil {
		t.Fatalf("ParseRecords: %v", err)
	}
	if len(got) != 1 || !reflect.DeepEqual(got[0], rb) {
		t.Errorf("round trip mismatch:\n got: %#v\nwant: %#v", got, rb)
	}
}

func TestRecordBinding_FuncFieldRoundTrip(t *testing.T) {
	// A computed field survives the var round trip: name plus arg order.
	rb := models.RecordBinding{
		Target: "card",
		Op:     ops.TableQuery{Field: "plugins"},
		Key:    models.RefConstant("x"),
		Fields: []models.RecordFieldBinding{
			{Target: "titleField", Func: &models.FuncCall{Func: "cardTitle", Args: []string{"name", "version"}}},
		},
	}
	src := "package p\nimport (\n\"example.com/garnish/app/models\"\n\"example.com/garnish/app/ops\"\n)\n" + EmitRecord(rb)
	got, err := ParseRecords("p.go", []byte(src))
	if err != nil {
		t.Fatalf("ParseRecords: %v", err)
	}
	if len(got) != 1 || !reflect.DeepEqual(got[0], rb) {
		t.Errorf("round trip mismatch:\n got: %#v\nwant: %#v", got, rb)
	}
}

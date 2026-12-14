package datasetio

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// TestRecordField_TabBadgeCountRoundTrip: a TabBadgeCount binding keeps
// its TabIndex through emit/parse, and emits the direct
// SetTabBadgeCount(<rail>, <int-coerced value>) call.
func TestRecordField_TabBadgeCountRoundTrip(t *testing.T) {
	rb := models.RecordBinding{
		Target: "card",
		Op:     ops.TableQuery{Field: "tickets"},
		Fields: []models.RecordFieldBinding{
			{Target: "tv", Column: "unread", Field: "TabBadgeCount", TabIndex: 1},
		},
	}
	src := "package p\nimport (\n\"example.com/garnish/app/models\"\n\"example.com/garnish/app/ops\"\n)\n" + EmitRecord(rb)
	back, err := ParseRecords("roundtrip.go", []byte(src))
	if err != nil {
		t.Fatalf("ParseRecords: %v", err)
	}
	if len(back) != 1 || len(back[0].Fields) != 1 {
		t.Fatalf("round trip lost the binding: %+v", back)
	}
	f := back[0].Fields[0]
	if f.TabIndex != 1 || f.Column != "unread" || f.Field != "TabBadgeCount" {
		t.Fatalf("round-tripped binding = %+v, want TabBadgeCount/1/unread", f)
	}

	got, err := EmitBindRecords([]models.RecordBinding{rb}, bindContext(map[string]string{"card": "Container", "tv": "TabView"}))
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	if !strings.Contains(got, ".SetTabBadgeCount(1, ") {
		t.Errorf("bind statement lacks .SetTabBadgeCount(1, :\n%s", got)
	}
	if !strings.Contains(got, "databinding.AsInt(gqlsource.RecordValue") {
		t.Errorf("badge value must go through the int coercer:\n%s", got)
	}
}

// TestRecordField_TabBadgeCountRefusedOffTabView: a TabBadgeCount binding
// on any non-TabView target refuses, naming the type.
func TestRecordField_TabBadgeCountRefusedOffTabView(t *testing.T) {
	ds := models.Dataset{ItemBindings: []models.RecordFieldBinding{
		{Target: "acc", Column: "unread", Field: "TabBadgeCount", TabIndex: 0},
	}}
	_, err := emitItemUpdater(ds, bindContext(map[string]string{"acc": "Accordion"}))
	if err == nil {
		t.Fatal("TabBadgeCount on an Accordion must refuse")
	}
	if !strings.Contains(err.Error(), "Accordion") {
		t.Errorf("refusal = %q, want it to name the Accordion type", err.Error())
	}
}

// TestRecordField_IntPropertyBinds: a CompletedThrough binding emits
// SetCompletedThrough through the int coercer (the generic Fields path).
func TestRecordField_IntPropertyBinds(t *testing.T) {
	ds := models.Dataset{ItemBindings: []models.RecordFieldBinding{
		{Target: "step", Column: "stage", Field: "CompletedThrough"},
	}}
	got, err := emitItemUpdater(ds, bindContext(map[string]string{"step": "Stepper"}))
	if err != nil {
		t.Fatalf("emitItemUpdater: %v", err)
	}
	want := `databinding.SetWidgetField(step, "Stepper", "CompletedThrough", databinding.AsInt(gqlsource.RecordValue(r.Record, "stage")))`
	if !strings.Contains(got, want) {
		t.Errorf("missing int-property apply %q:\n%s", want, got)
	}
}

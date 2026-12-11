package datasetio

import (
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/ops"
)

// Emitter edges. Everything here is reachable from the designer in a few
// clicks, and each one either produces code that does not compile or code that
// compiles and does the wrong thing — the second being the worse half, because
// nothing reports it.

// Each field input type gets the coercer that matches it. A switch group
// handed AsString would set its checked state from a string, and the
// mismatch shows up as a control that is simply always off.
func TestEmitBindRecords_CoercesPerFieldInputType(t *testing.T) {
	types := map[string]string{
		"card":     "Container",
		"title":    "Label",
		"archived": "ButtonGroup",
	}
	got, err := EmitBindRecords([]models.RecordBinding{{
		Target: "card",
		Op:     ops.TableQuery{Field: "tickets"},
		Key:    models.RefConstant("t-1"),
		Fields: []models.RecordFieldBinding{
			{Target: "title", Column: "title", Field: "Text"},
			{Target: "archived", Column: "archived", Field: "Checked"},
		},
	}}, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	parseRecordBody(t, got)

	for _, want := range []string{
		`databinding.AsString(gqlsource.RecordValue(row, "title"))`,
		`databinding.AsBool(gqlsource.RecordValue(row, "archived"))`,
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

// One column shown by two controls is legitimate — a title in a header and
// again in a field. Both setters run; the projection asks for the column once,
// because a repeated selection is a malformed query.
func TestEmitBindRecords_OneColumnTwoWidgetsProjectsItOnce(t *testing.T) {
	types := map[string]string{"card": "Container", "heading": "Label", "title": "Label"}
	got, err := EmitBindRecords([]models.RecordBinding{{
		Target: "card",
		Op:     ops.TableQuery{Field: "tickets"},
		Key:    models.RefConstant("t-1"),
		Fields: []models.RecordFieldBinding{
			{Target: "heading", Column: "title", Field: "Text"},
			{Target: "title", Column: "title", Field: "Text"},
		},
	}}, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	parseRecordBody(t, got)

	if !strings.Contains(got, `Fields: []string{"title"}`) {
		t.Errorf("projection is not deduped:\n%s", got)
	}
	if n := strings.Count(got, `gqlsource.RecordValue(row, "title")`); n != 2 {
		t.Errorf("%d setters read the column, want 2 (both controls show it)", n)
	}
}

// A field binding with no column is what the picker leaves behind between two
// choices. It contributes nothing rather than emitting a read of "".
func TestEmitBindRecords_SkipsIncompleteFieldBindings(t *testing.T) {
	types := map[string]string{"card": "Container", "title": "Label", "spare": "Label"}
	got, err := EmitBindRecords([]models.RecordBinding{{
		Target: "card",
		Op:     ops.TableQuery{Field: "tickets"},
		Key:    models.RefConstant("t-1"),
		Fields: []models.RecordFieldBinding{
			{Target: "title", Column: "title", Field: "Text"},
			{Target: "spare", Column: ""},
			{Target: "", Column: "orphan"},
		},
	}}, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	parseRecordBody(t, got)

	if strings.Contains(got, `RecordValue(row, "")`) || strings.Contains(got, `"orphan"`) {
		t.Errorf("an incomplete field binding was emitted:\n%s", got)
	}
	if !strings.Contains(got, `Fields: []string{"title"}`) {
		t.Errorf("the complete binding did not survive:\n%s", got)
	}
}

// A scope with no Op has no query to run. Erroring is right — but the error has
// to name the scope, because it is what the caller writes into the generated
// file for the author to read.
func TestEmitBindRecords_ScopeWithNoTableReportsWhichOne(t *testing.T) {
	types := map[string]string{"card": "Container"}
	_, err := EmitBindRecords([]models.RecordBinding{{Target: "card"}}, bindContext(types))
	if err == nil {
		t.Fatal("a scope with no table emitted without complaint")
	}
	if !strings.Contains(err.Error(), "card") {
		t.Errorf("error %q does not name the scope", err)
	}
}

// A key reading an output the master does not have — a master retyped from
// Table to Container, a hand-edited file — must not emit a call to a method
// that isn't there. The error names the widget type and the output.
func TestEmitBindRecords_KeyOnAWidgetWithoutThatOutput(t *testing.T) {
	types := map[string]string{"card": "Container", "not-a-list": "Label"}
	_, err := EmitBindRecords([]models.RecordBinding{{
		Target: "card",
		Op:     ops.TableQuery{Field: "tickets"},
		Key:    models.RefWidget("not-a-list", "selectedRow"),
	}}, bindContext(types))
	if err == nil {
		t.Fatal("a key on a widget with no such output emitted without complaint")
	}
	if !strings.Contains(err.Error(), "selectedRow") {
		t.Errorf("error %q does not name the output it could not find", err)
	}
}

// A context key has no provider yet. Whatever it emits has to be INERT — a
// closure that reads no id — rather than the context name as a literal, which
// would query for a record whose id is the string "selectedTicket" and fail on
// the server with a message about a malformed uuid.
func TestEmitBindRecords_ContextKeyIsInertNotALiteral(t *testing.T) {
	types := map[string]string{"card": "Container", "title": "Label"}
	got, err := EmitBindRecords([]models.RecordBinding{{
		Target: "card",
		Op:     ops.TableQuery{Field: "tickets"},
		Key:    models.Ref{Kind: models.RefKindContext, Source: "selectedTicket"},
		Fields: []models.RecordFieldBinding{{Target: "title", Column: "title", Field: "Text"}},
	}}, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	parseRecordBody(t, got)

	if strings.Contains(got, `"selectedTicket"`) {
		t.Errorf("the context key name was emitted as an id literal:\n%s", got)
	}
	if !strings.Contains(got, `Key: func() string { return "" }`) {
		t.Errorf("a context key must read no id until its provider lands:\n%s", got)
	}
	// The fields still bind, so the form is one setter away from working.
	if !strings.Contains(got, `gqlsource.RecordValue(row, "title")`) {
		t.Errorf("the fields were dropped along with the unusable key:\n%s", got)
	}
}

// A scope whose id comes from outside AND whose fields cross a join is the
// shape a reusable detail widget has: no Key, a nested projection, and a setter
// its host drives. The three have to hold together in one emit.
func TestEmitBindRecords_KeylessScopeWithJoinedFields(t *testing.T) {
	bc := bindContext(map[string]string{"bug": "Container", "owner-name": "Label"})
	bc.RootID = "bug"
	bc.RecvVar = "bug"
	records := []models.RecordBinding{{
		Target: "bug",
		Op:     ops.TableQuery{Field: "bugs"},
		Fields: []models.RecordFieldBinding{{Target: "owner-name", Column: "owner.name", Field: "Text"}},
	}}

	got, err := EmitBindRecords(records, bc)
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	parseRecordBody(t, got)
	if !strings.Contains(got, `Fields: []string{"owner.name"}`) {
		t.Errorf("the joined path is missing from the projection:\n%s", got)
	}
	if strings.Contains(got, "\n\t\tKey:") {
		t.Errorf("a keyless scope emitted a Key:\n%s", got)
	}

	setters := EmitRecordSetters(records, "Bug", bc)
	if !strings.Contains(setters, "func (bug *Bug) SetRecordID(id string)") {
		t.Errorf("no setter for the scope its host has to drive:\n%s", setters)
	}
}

// The root scope is the receiver, so nothing about it may be looked up by id —
// not in the variable block, not in the setter. A FindByID there declares a
// variable shadowing the receiver, typed against the page's own struct as seen
// from another package.
func TestEmitBindRecords_RootScopeNeverLooksItselfUp(t *testing.T) {
	bc := bindContext(map[string]string{"bug": "Container", "title": "Label"})
	bc.RootID = "bug"
	bc.RecvVar = "bug"
	got, err := EmitBindRecords([]models.RecordBinding{{
		Target: "bug",
		Op:     ops.TableQuery{Field: "bugs"},
		Fields: []models.RecordFieldBinding{{Target: "title", Column: "title", Field: "Text"}},
	}}, bc)
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	parseRecordBody(t, got)

	if strings.Contains(got, `core.FindByID(bug, "bug")`) {
		t.Errorf("the root scope looked itself up:\n%s", got)
	}
	// A child still is looked up, and by the receiver.
	if !strings.Contains(got, `title, _ := core.FindByID(bug, "title")`) {
		t.Errorf("a child field was not resolved through the receiver:\n%s", got)
	}
}

// Two scopes on one page each get their own source, pump, and attachment, and
// nothing is shared between them.
func TestEmitBindRecords_TwoScopesEachGetTheirOwnWiring(t *testing.T) {
	types := map[string]string{
		"bug-card": "Container", "title": "Label",
		"comment-card": "Container", "body": "Label",
	}
	got, err := EmitBindRecords([]models.RecordBinding{
		{
			Target: "bug-card", Op: ops.TableQuery{Field: "bugs"},
			Fields: []models.RecordFieldBinding{{Target: "title", Column: "title", Field: "Text"}},
		},
		{
			Target: "comment-card", Op: ops.TableQuery{Field: "comments"},
			Fields: []models.RecordFieldBinding{{Target: "body", Column: "body", Field: "Text"}},
		},
	}, bindContext(types))
	if err != nil {
		t.Fatalf("EmitBindRecords: %v", err)
	}
	parseRecordBody(t, got)

	for _, want := range []string{
		"bug_cardRec := gqlsource.NewRecord(",
		"comment_cardRec := gqlsource.NewRecord(",
		"bug_card.OnUpdate = bug_cardRec.Poll",
		"comment_card.OnUpdate = comment_cardRec.Poll",
		"databinding.AttachRecord(bug_card, ",
		"databinding.AttachRecord(comment_card, ",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
	// One core.FindByID per widget, however many bindings mention it.
	if n := strings.Count(got, "core.FindByID(p,"); n != 4 {
		t.Errorf("%d widget lookups, want 4 (two scopes, two fields)", n)
	}
}

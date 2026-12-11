package models_test

import (
	"bytes"
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"example.com/garnish/app/models/modelemit"
	"example.com/garnish/app/models/modelread"
)

// Round-trip: emit -> parse -> re-emit must be byte-identical to the
// first emit. Catches drift in formatting, tag quoting, field ordering,
// or imports.
func TestModelIO_EmitParseEmitIdempotent(t *testing.T) {
	tbl := models.Table{
		Name: "Account",
		Fields: []models.TableField{
			{Name: "ID", Type: "string", Validators: "uuid"},
			{Name: "Email", Type: "string", Validators: "email,required"},
			{Name: "Created", Type: "time.Time"},
			{Name: "Tags", Type: "[]string"},
		},
	}
	first, err := modelemit.EmitTable(tbl, nil)
	if err != nil {
		t.Fatalf("first emit: %v", err)
	}

	parsed, ok, err := modelread.ParseTable(first)
	if err != nil || !ok {
		t.Fatalf("parse round-trip: ok=%v err=%v", ok, err)
	}

	second, err := modelemit.EmitTable(parsed, first)
	if err != nil {
		t.Fatalf("second emit: %v", err)
	}
	if !bytes.Equal(first, second) {
		t.Errorf("round-trip not byte-identical\nfirst:\n%s\nsecond:\n%s", first, second)
	}
}

// Round-trip with subscribers: emit -> parse -> re-emit byte-identical.
// Catches drift in init() ordering, publisher var formatting, or stub
// emission.
func TestModelIO_SubscribersRoundTripIdempotent(t *testing.T) {
	tbl := models.Table{
		Name: "User",
		Fields: []models.TableField{
			{Name: "Name", Type: "string"},
			{Name: "Email", Type: "string", Validators: "email"},
		},
		Subscribers: []models.Subscriber{
			{Name: "onUserAdded", EventType: "insert"},
			{Name: "onUserChanged", EventType: "update"},
			{Name: "onUserPurged", EventType: "delete"},
		},
	}
	first, err := modelemit.EmitTable(tbl, nil)
	if err != nil {
		t.Fatalf("first emit: %v", err)
	}
	parsed, ok, err := modelread.ParseTable(first)
	if err != nil || !ok {
		t.Fatalf("parse: ok=%v err=%v", ok, err)
	}
	if len(parsed.Subscribers) != 3 {
		t.Fatalf("expected 3 subscribers parsed, got %d: %+v", len(parsed.Subscribers), parsed.Subscribers)
	}
	second, err := modelemit.EmitTable(parsed, first)
	if err != nil {
		t.Fatalf("second emit: %v", err)
	}
	if !bytes.Equal(first, second) {
		t.Errorf("subscriber round-trip not byte-identical\nfirst:\n%s\nsecond:\n%s", first, second)
	}
}

// Hand-edited content (a method) survives a designer save followed by a
// fresh parse. This is the core "user-editable models" guarantee.
func TestModelIO_HandEditedMethodSurvives(t *testing.T) {
	tbl := models.Table{
		Name: "User",
		Fields: []models.TableField{
			{Name: "Name", Type: "string"},
		},
	}
	emitted, err := modelemit.EmitTable(tbl, nil)
	if err != nil {
		t.Fatalf("first emit: %v", err)
	}

	// Inject a hand-written method.
	const method = `

// Greet returns a friendly greeting.
func (u *User) Greet() string {
	return "hi " + u.Name.Get()
}
`
	withMethod := append([]byte(nil), emitted...)
	withMethod = append(withMethod, []byte(method)...)

	// Designer adds a new field.
	tbl.Fields = append(tbl.Fields, models.TableField{Name: "Email", Type: "string", Validators: "email"})

	updated, err := modelemit.EmitTable(tbl, withMethod)
	if err != nil {
		t.Fatalf("re-emit: %v", err)
	}
	src := string(updated)

	if !strings.Contains(src, "func (u *User) Greet() string") {
		t.Errorf("Greet method dropped after re-emit:\n%s", src)
	}
	if !strings.Contains(src, `return "hi " + u.Name.Get()`) {
		t.Errorf("Greet body dropped:\n%s", src)
	}
	if !strings.Contains(src, "Email widgets.Field[string]") {
		t.Errorf("new Email field missing:\n%s", src)
	}

	// Parse should still surface both fields.
	parsed, ok, err := modelread.ParseTable(updated)
	if err != nil || !ok {
		t.Fatalf("parse after re-emit: ok=%v err=%v", ok, err)
	}
	if len(parsed.Fields) != 2 {
		t.Fatalf("expected 2 fields after re-emit, got %d: %+v", len(parsed.Fields), parsed.Fields)
	}
}

// EnumValues, Check, and Description survive a modelemit → modelread →
// modelemit round trip via Go struct tags. The UI authors these on a
// TableField in the inspector; this is the contract that ensures they
// reappear after a project save+reload.
func TestModelIO_EnumCheckDescriptionRoundTrip(t *testing.T) {
	tbl := models.Table{
		Name: "Ticket",
		Fields: []models.TableField{
			{
				Name:        "Priority",
				Type:        "string",
				EnumValues:  []string{"low", "medium", "high"},
				Validators:  "required",
				Description: "Triage priority",
			},
			{
				Name:        "Score",
				Type:        "int",
				Check:       "Score >= 0",
				Description: "Non-negative",
			},
		},
	}
	emitted, err := modelemit.EmitTable(tbl, nil)
	if err != nil {
		t.Fatalf("emit: %v", err)
	}
	parsed, ok, err := modelread.ParseTable(emitted)
	if err != nil || !ok {
		t.Fatalf("parse: ok=%v err=%v\n%s", ok, err, emitted)
	}
	if len(parsed.Fields) != 2 {
		t.Fatalf("got %d fields, want 2\n%s", len(parsed.Fields), emitted)
	}

	got := map[string]models.TableField{}
	for _, f := range parsed.Fields {
		got[f.Name] = f
	}
	if !stringSlicesEqual(got["Priority"].EnumValues, []string{"low", "medium", "high"}) {
		t.Errorf("Priority.EnumValues = %v, want [low medium high]", got["Priority"].EnumValues)
	}
	if got["Priority"].Description != "Triage priority" {
		t.Errorf("Priority.Description = %q, want %q", got["Priority"].Description, "Triage priority")
	}
	if got["Priority"].Validators != "required" {
		t.Errorf("Priority.Validators = %q, want required", got["Priority"].Validators)
	}
	if got["Score"].Check != "Score >= 0" {
		t.Errorf("Score.Check = %q, want %q", got["Score"].Check, "Score >= 0")
	}

	// Second emit byte-identical to the first — the new tags don't drift.
	second, err := modelemit.EmitTable(parsed, emitted)
	if err != nil {
		t.Fatalf("second emit: %v", err)
	}
	if !bytes.Equal(emitted, second) {
		t.Errorf("enum/check/desc round-trip not byte-identical\nfirst:\n%s\nsecond:\n%s", emitted, second)
	}
}

func stringSlicesEqual(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// Emit, append a method, parse, re-emit — the second emit must be
// byte-identical to (emitted + method) so the user's manual edits don't
// trigger spurious diffs on every designer save.
func TestModelIO_StableEmitAfterHandEdit(t *testing.T) {
	tbl := models.Table{
		Name: "User",
		Fields: []models.TableField{
			{Name: "Name", Type: "string"},
		},
	}
	emitted, err := modelemit.EmitTable(tbl, nil)
	if err != nil {
		t.Fatalf("first emit: %v", err)
	}

	const method = "\n\nfunc (u *User) Hi() string { return \"hi\" }\n"
	handEdited := append(append([]byte(nil), emitted...), []byte(method)...)

	parsed, _, err := modelread.ParseTable(handEdited)
	if err != nil {
		t.Fatalf("parse: %v", err)
	}

	reemitted, err := modelemit.EmitTable(parsed, handEdited)
	if err != nil {
		t.Fatalf("re-emit: %v", err)
	}

	// Re-emitting again with no parsed-content change must be byte-identical.
	thirdEmit, err := modelemit.EmitTable(parsed, reemitted)
	if err != nil {
		t.Fatalf("third emit: %v", err)
	}
	if !bytes.Equal(reemitted, thirdEmit) {
		t.Errorf("re-emit not stable after hand-edit\nsecond:\n%s\nthird:\n%s", reemitted, thirdEmit)
	}
	if !strings.Contains(string(thirdEmit), "func (u *User) Hi()") {
		t.Errorf("hand-edit lost on third emit:\n%s", thirdEmit)
	}
}

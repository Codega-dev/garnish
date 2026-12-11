package modelemit

import (
	"bytes"
	"go/parser"
	"go/token"
	"strings"
	"testing"

	"example.com/garnish/app/models"
)

func tableUserWithSubs() models.Table {
	return models.Table{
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
}

// Fresh emit produces a parseable file containing publishers, Change
// struct, init(), and one stub function per subscriber.
func TestEmitTable_FreshWithSubscribers(t *testing.T) {
	out, err := EmitTable(tableUserWithSubs(), nil)
	if err != nil {
		t.Fatalf("EmitTable: %v", err)
	}
	src := string(out)
	if _, err := parser.ParseFile(token.NewFileSet(), "", out, parser.AllErrors); err != nil {
		t.Fatalf("emitted source doesn't parse: %v\n%s", err, src)
	}
	for _, want := range []string{
		`"github.com/ricochet2200/glimmer/core"`,
		"type User struct {",
		"type UserChange struct {",
		"UserInserted core.Publisher[*User]",
		"UserUpdated  core.Publisher[UserChange]",
		"UserDeleted  core.Publisher[*User]",
		"func init()",
		"UserInserted.Subscribe(onUserAdded)",
		"UserUpdated.Subscribe(onUserChanged)",
		"UserDeleted.Subscribe(onUserPurged)",
		"func onUserAdded(u *User)",
		"func onUserChanged(c UserChange)",
		"func onUserPurged(u *User)",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("missing expected substring %q in:\n%s", want, src)
		}
	}
}

// Re-emit with a subscribers list of zero produces a file without an
// init() block. Publishers + Change struct stay (they're part of the
// runtime contract). Existing handler functions are preserved as orphans.
func TestEmitTable_NoSubscribersOmitsInit(t *testing.T) {
	out, err := EmitTable(models.Table{Name: "User",
		Fields: []models.TableField{{Name: "Name", Type: "string"}}}, nil)
	if err != nil {
		t.Fatalf("EmitTable: %v", err)
	}
	src := string(out)
	if strings.Contains(src, "func init()") {
		t.Errorf("expected no init() when no subscribers:\n%s", src)
	}
	for _, want := range []string{
		"type User struct {",
		"type UserChange struct {",
		"UserInserted core.Publisher[*User]",
	} {
		if !strings.Contains(src, want) {
			t.Errorf("missing %q:\n%s", want, src)
		}
	}
}

// Idempotence: emit twice with the same subscribers → byte-identical.
func TestEmitTable_SubscribersIdempotent(t *testing.T) {
	tbl := tableUserWithSubs()
	first, err := EmitTable(tbl, nil)
	if err != nil {
		t.Fatalf("first emit: %v", err)
	}
	second, err := EmitTable(tbl, first)
	if err != nil {
		t.Fatalf("second emit: %v", err)
	}
	if !bytes.Equal(first, second) {
		t.Errorf("emit not idempotent\nfirst:\n%s\nsecond:\n%s", first, second)
	}
}

// User-written handler bodies survive a designer save.
func TestEmitTable_PreservesHandlerBody(t *testing.T) {
	tbl := tableUserWithSubs()
	first, err := EmitTable(tbl, nil)
	if err != nil {
		t.Fatalf("first emit: %v", err)
	}
	// Replace the stub onUserAdded body with something the user wrote.
	withBody := strings.Replace(string(first),
		"func onUserAdded(u *User) {\n\t// user-written\n}",
		"func onUserAdded(u *User) {\n\tlog.Printf(\"new user: %s\", u.Name.Get())\n}",
		1,
	)
	if withBody == string(first) {
		t.Fatalf("test fixture failed to inject user body")
	}

	out, err := EmitTable(tbl, []byte(withBody))
	if err != nil {
		t.Fatalf("re-emit: %v", err)
	}
	if !strings.Contains(string(out), `log.Printf("new user: %s", u.Name.Get())`) {
		t.Errorf("user-written handler body lost on re-emit:\n%s", out)
	}
	// Designer's init() registration must still be present.
	if !strings.Contains(string(out), "UserInserted.Subscribe(onUserAdded)") {
		t.Errorf("init() registration missing:\n%s", out)
	}
}

// Adding a subscriber appends a stub but doesn't touch existing handlers.
func TestEmitTable_AddSubscriberAppendsStub(t *testing.T) {
	tbl := tableUserWithSubs()
	first, err := EmitTable(tbl, nil)
	if err != nil {
		t.Fatalf("first emit: %v", err)
	}
	// User adds a handler body.
	withBody := strings.Replace(string(first),
		"func onUserAdded(u *User) {\n\t// user-written\n}",
		"func onUserAdded(u *User) {\n\tprintln(\"hi\")\n}",
		1,
	)

	// Add a fourth subscriber.
	tbl.Subscribers = append(tbl.Subscribers, models.Subscriber{Name: "onUserAuditCreate", EventType: "insert"})
	out, err := EmitTable(tbl, []byte(withBody))
	if err != nil {
		t.Fatalf("re-emit: %v", err)
	}
	src := string(out)
	if !strings.Contains(src, "UserInserted.Subscribe(onUserAuditCreate)") {
		t.Errorf("new subscriber not registered:\n%s", src)
	}
	if !strings.Contains(src, "func onUserAuditCreate(u *User)") {
		t.Errorf("new handler stub not appended:\n%s", src)
	}
	if !strings.Contains(src, `println("hi")`) {
		t.Errorf("existing user body lost:\n%s", src)
	}
}

// Removing a subscriber from the diagram drops the registration but keeps
// the handler function (preserved as orphan code so the user doesn't lose
// their implementation).
func TestEmitTable_RemoveSubscriberKeepsHandler(t *testing.T) {
	tbl := tableUserWithSubs()
	first, err := EmitTable(tbl, nil)
	if err != nil {
		t.Fatalf("first emit: %v", err)
	}

	// Drop onUserPurged.
	tbl.Subscribers = tbl.Subscribers[:2]
	out, err := EmitTable(tbl, first)
	if err != nil {
		t.Fatalf("re-emit: %v", err)
	}
	src := string(out)
	if strings.Contains(src, "UserDeleted.Subscribe(onUserPurged)") {
		t.Errorf("removed subscriber still registered:\n%s", src)
	}
	if !strings.Contains(src, "func onUserPurged(u *User)") {
		t.Errorf("orphan handler removed (should be preserved):\n%s", src)
	}
}

// Removing all subscribers drops the init() block entirely.
func TestEmitTable_RemoveAllSubscribersDropsInit(t *testing.T) {
	tbl := tableUserWithSubs()
	first, err := EmitTable(tbl, nil)
	if err != nil {
		t.Fatalf("first emit: %v", err)
	}
	tbl.Subscribers = nil
	out, err := EmitTable(tbl, first)
	if err != nil {
		t.Fatalf("re-emit: %v", err)
	}
	src := string(out)
	if strings.Contains(src, "func init()") {
		t.Errorf("init() should be removed when no subscribers remain:\n%s", src)
	}
	// Publishers stay.
	if !strings.Contains(src, "UserInserted core.Publisher[*User]") {
		t.Errorf("publishers should remain even without subscribers:\n%s", src)
	}
}

// Hand-written user methods unrelated to subscribers continue to be
// preserved (regression guard for the Phase 1 splice contract).
func TestEmitTable_PreservesUserMethodsAlongsideSubscribers(t *testing.T) {
	tbl := tableUserWithSubs()
	first, err := EmitTable(tbl, nil)
	if err != nil {
		t.Fatalf("first emit: %v", err)
	}
	withMethod := append([]byte(nil), first...)
	withMethod = append(withMethod, []byte("\n\nfunc (u *User) FullName() string { return u.Name.Get() }\n")...)

	out, err := EmitTable(tbl, withMethod)
	if err != nil {
		t.Fatalf("re-emit: %v", err)
	}
	if !strings.Contains(string(out), "func (u *User) FullName() string") {
		t.Errorf("user method dropped:\n%s", out)
	}
}

// EventType empty (or unrecognised) defaults to insert.
func TestEmitTable_EmptyEventTypeDefaultsToInsert(t *testing.T) {
	tbl := models.Table{
		Name:        "User",
		Fields:      []models.TableField{{Name: "Name", Type: "string"}},
		Subscribers: []models.Subscriber{{Name: "onAny"}}, // EventType empty
	}
	out, err := EmitTable(tbl, nil)
	if err != nil {
		t.Fatalf("EmitTable: %v", err)
	}
	if !strings.Contains(string(out), "UserInserted.Subscribe(onAny)") {
		t.Errorf("empty EventType should default to insert:\n%s", out)
	}
}

// Subscribers with invalid Go-identifier names are silently skipped.
func TestEmitTable_InvalidSubscriberNameSkipped(t *testing.T) {
	tbl := models.Table{
		Name:   "User",
		Fields: []models.TableField{{Name: "Name", Type: "string"}},
		Subscribers: []models.Subscriber{
			{Name: "valid", EventType: "insert"},
			{Name: "has space", EventType: "insert"},      // skipped
			{Name: "1leading-digit", EventType: "insert"}, // skipped
		},
	}
	out, err := EmitTable(tbl, nil)
	if err != nil {
		t.Fatalf("EmitTable: %v", err)
	}
	src := string(out)
	if !strings.Contains(src, "Subscribe(valid)") {
		t.Errorf("valid subscriber missing:\n%s", src)
	}
	if strings.Contains(src, "Subscribe(has space)") || strings.Contains(src, "1leading") {
		t.Errorf("invalid subscriber leaked into init():\n%s", src)
	}
}

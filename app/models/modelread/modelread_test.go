package modelread

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseTable_Generated(t *testing.T) {
	src := []byte(`package models

import "example.com/garnish/widgets"

// User is the generated model.
type User struct {
	Name  widgets.Field[string] ` + "`" + `validate:""` + "`" + `
	Email widgets.Field[string] ` + "`" + `validate:"email"` + "`" + `
	Age   widgets.Field[int]    ` + "`" + `validate:"min=0"` + "`" + `
}
`)
	tbl, ok, err := ParseTable(src)
	if err != nil {
		t.Fatalf("ParseTable: %v", err)
	}
	if !ok {
		t.Fatalf("expected struct found, got ok=false")
	}
	if tbl.Name != "User" {
		t.Errorf("Name = %q, want User", tbl.Name)
	}
	if len(tbl.Fields) != 3 {
		t.Fatalf("len(Fields) = %d, want 3", len(tbl.Fields))
	}
	want := []struct {
		name, typ, validators string
	}{
		{"Name", "string", ""},
		{"Email", "string", "email"},
		{"Age", "int", "min=0"},
	}
	for i, w := range want {
		f := tbl.Fields[i]
		if f.Name != w.name || f.Type != w.typ || f.Validators != w.validators {
			t.Errorf("Fields[%d] = %+v, want {%s %s %s}", i, f, w.name, w.typ, w.validators)
		}
	}
}

func TestParseTable_IgnoresMethodsAndOtherDecls(t *testing.T) {
	src := []byte(`package models

import (
	"fmt"
	"example.com/garnish/widgets"
)

const Greeting = "hi"

var counter int

type User struct {
	Name widgets.Field[string] ` + "`" + `validate:""` + "`" + `
}

func (u *User) Greet() string {
	return fmt.Sprintf("%s, %s", Greeting, u.Name.Get())
}

type helper struct{ x int }
`)
	tbl, ok, err := ParseTable(src)
	if err != nil {
		t.Fatalf("ParseTable: %v", err)
	}
	if !ok {
		t.Fatalf("expected struct found")
	}
	if tbl.Name != "User" {
		t.Errorf("Name = %q, want User", tbl.Name)
	}
	if len(tbl.Fields) != 1 || tbl.Fields[0].Name != "Name" {
		t.Errorf("Fields = %+v, want one Name field", tbl.Fields)
	}
}

func TestParseTable_SkipsNonFieldT(t *testing.T) {
	// User-added non-Field columns are ignored — they're not designer-owned.
	src := []byte(`package models

import "example.com/garnish/widgets"

type User struct {
	Name      widgets.Field[string] ` + "`" + `validate:""` + "`" + `
	UserAdded string
	private   widgets.Field[int]
}
`)
	tbl, _, err := ParseTable(src)
	if err != nil {
		t.Fatalf("ParseTable: %v", err)
	}
	// Only Name surfaces. UserAdded is plain string (skipped). private is
	// lowercase + Field[int] — still surfaces as a field because the parser
	// doesn't filter by export, but the modelemit side won't emit it on
	// next save (skipping invalid identifiers). Verify just Name is here:
	got := []string{}
	for _, f := range tbl.Fields {
		got = append(got, f.Name)
	}
	wantContains := "Name"
	hasName := false
	for _, n := range got {
		if n == wantContains {
			hasName = true
		}
		if n == "UserAdded" {
			t.Errorf("non-Field user field UserAdded surfaced as a table field")
		}
	}
	if !hasName {
		t.Errorf("Name field missing: got %v", got)
	}
}

func TestParseTable_NoStructReturnsFalse(t *testing.T) {
	src := []byte(`package models

import "fmt"

func Hello() { fmt.Println("hi") }
`)
	_, ok, err := ParseTable(src)
	if err != nil {
		t.Fatalf("ParseTable: %v", err)
	}
	if ok {
		t.Errorf("expected ok=false for file with no struct")
	}
}

func TestParseTable_MalformedReturnsError(t *testing.T) {
	src := []byte(`package models { this is not Go`)
	_, _, err := ParseTable(src)
	if err == nil {
		t.Errorf("expected parse error for malformed source")
	}
}

// Subscribers in a generated init() block are recovered on parse, with
// their EventType derived from the publisher receiver name.
func TestParseTable_RecoversSubscribers(t *testing.T) {
	src := []byte(`package models

import (
	"example.com/garnish/widgets"
	"github.com/ricochet2200/glimmer/core"
)

type User struct {
	Name widgets.Field[string]
}

type UserChange struct {
	Before *User
	After  *User
}

var (
	UserInserted core.Publisher[*User]
	UserUpdated  core.Publisher[UserChange]
	UserDeleted  core.Publisher[*User]
)

func init() {
	UserInserted.Subscribe(onUserAdded)
	UserUpdated.Subscribe(onUserChanged)
	UserDeleted.Subscribe(onUserPurged)
	// User-added unrelated call should be ignored.
	someUnrelated.Subscribe(noise)
}

func onUserAdded(u *User)     {}
func onUserChanged(c UserChange) {}
func onUserPurged(u *User)    {}
`)
	tbl, ok, err := ParseTable(src)
	if err != nil {
		t.Fatalf("ParseTable: %v", err)
	}
	if !ok {
		t.Fatalf("expected struct found")
	}
	if len(tbl.Subscribers) != 3 {
		t.Fatalf("expected 3 subscribers, got %d: %+v", len(tbl.Subscribers), tbl.Subscribers)
	}
	want := map[string]string{
		"onUserAdded":   "insert",
		"onUserChanged": "update",
		"onUserPurged":  "delete",
	}
	for _, s := range tbl.Subscribers {
		if want[s.Name] != s.EventType {
			t.Errorf("subscriber %q: EventType=%q, want %q", s.Name, s.EventType, want[s.Name])
		}
	}
}

// Files without an init() block surface no subscribers — Subscribers slice
// is nil and the rest of the parse still succeeds.
func TestParseTable_NoInitNoSubscribers(t *testing.T) {
	src := []byte(`package models

import "example.com/garnish/widgets"

type User struct {
	Name widgets.Field[string]
}
`)
	tbl, _, err := ParseTable(src)
	if err != nil {
		t.Fatalf("ParseTable: %v", err)
	}
	if len(tbl.Subscribers) != 0 {
		t.Errorf("expected 0 subscribers, got %+v", tbl.Subscribers)
	}
}

func TestParseTable_HandlesComplexTypes(t *testing.T) {
	src := []byte(`package models

import "example.com/garnish/widgets"

type Doc struct {
	Tags    widgets.Field[[]string]
	Owner   widgets.Field[*User]
	Created widgets.Field[time.Time]
}
`)
	tbl, _, err := ParseTable(src)
	if err != nil {
		t.Fatalf("ParseTable: %v", err)
	}
	want := map[string]string{
		"Tags":    "[]string",
		"Owner":   "*User",
		"Created": "time.Time",
	}
	got := map[string]string{}
	for _, f := range tbl.Fields {
		got[f.Name] = f.Type
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("Field %s: got Type=%q, want %q", k, got[k], v)
		}
	}
}

func TestLoadAll_ReadsDirectory(t *testing.T) {
	dir := t.TempDir()
	writeFile := func(name, body string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeFile("user.go", `package models
import "example.com/garnish/widgets"
type User struct {
	Name widgets.Field[string]
}`)
	writeFile("order.go", `package models
import "example.com/garnish/widgets"
type Order struct {
	Total widgets.Field[int]
}`)
	// Files that should be ignored:
	writeFile("user_test.go", `package models // ignored: test file`)
	writeFile("notes.txt", `not Go`)

	tables, diags, err := LoadAll(dir)
	if err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	if len(diags) != 0 {
		t.Errorf("unexpected diagnostics: %v", diags)
	}
	if len(tables) != 2 {
		t.Fatalf("expected 2 tables, got %d: %+v", len(tables), tables)
	}
	names := []string{tables[0].Name, tables[1].Name}
	if names[0] != "Order" && names[1] != "Order" {
		t.Errorf("expected Order in tables, got %v", names)
	}
}

func TestLoadAll_MissingDirReturnsEmpty(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "does-not-exist")
	tables, diags, err := LoadAll(dir)
	if err != nil {
		t.Fatalf("expected no error for missing dir, got %v", err)
	}
	if len(tables) != 0 || len(diags) != 0 {
		t.Errorf("expected empty results for missing dir, got tables=%v diags=%v", tables, diags)
	}
}

func TestLoadAll_MalformedFileGoesToDiagnostics(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "broken.go"), []byte("package "), 0o644); err != nil {
		t.Fatal(err)
	}
	tables, diags, err := LoadAll(dir)
	if err != nil {
		t.Fatalf("LoadAll: %v", err)
	}
	if len(tables) != 0 {
		t.Errorf("expected no tables, got %v", tables)
	}
	if len(diags) == 0 {
		t.Errorf("expected diagnostics for broken file")
	}
}

package modelemit

import (
	"bytes"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/models"
)

func tableUser() models.Table {
	return models.Table{
		NodeID: "n1",
		Name:   "User",
		Fields: []models.TableField{
			{Name: "Name", Type: "string"},
			{Name: "Email", Type: "string", Validators: "email"},
		},
	}
}

// Fresh emit produces a parseable Go file containing the expected
// package, import, and struct.
func TestEmitTable_Fresh(t *testing.T) {
	out, err := EmitTable(tableUser(), nil)
	if err != nil {
		t.Fatalf("EmitTable: %v", err)
	}
	src := string(out)
	if !strings.Contains(src, "package models") {
		t.Errorf("missing package clause:\n%s", src)
	}
	if !strings.Contains(src, `"example.com/garnish/widgets"`) {
		t.Errorf("missing widgets import:\n%s", src)
	}
	if !strings.Contains(src, "type User struct {") {
		t.Errorf("missing struct decl:\n%s", src)
	}
	if !strings.Contains(src, `Name  widgets.Field[string] `+"`validate:\"\"`") {
		t.Errorf("missing Name field with empty validator:\n%s", src)
	}
	if !strings.Contains(src, `Email widgets.Field[string] `+"`validate:\"email\"`") {
		t.Errorf("missing Email field with email validator:\n%s", src)
	}
	// Must parse cleanly.
	if _, err := parser.ParseFile(token.NewFileSet(), "", out, parser.AllErrors); err != nil {
		t.Errorf("emitted source doesn't parse: %v\n%s", err, src)
	}
}

// Idempotence: emit twice with the same input produces byte-identical
// output. First emit is fresh; second uses the first's output as
// existingSrc.
func TestEmitTable_Idempotent(t *testing.T) {
	tbl := tableUser()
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

// User-added method on the file survives a designer save byte-identical.
func TestEmitTable_PreservesMethod(t *testing.T) {
	first, err := EmitTable(tableUser(), nil)
	if err != nil {
		t.Fatalf("first emit: %v", err)
	}
	// Inject a hand-written method after the struct.
	method := "\n// Greet returns a friendly greeting.\nfunc (u *User) Greet() string {\n\treturn \"hi \" + u.Name.Get()\n}\n"
	withMethod := append([]byte(nil), first...)
	withMethod = append(withMethod, []byte(method)...)

	out, err := EmitTable(tableUser(), withMethod)
	if err != nil {
		t.Fatalf("re-emit: %v", err)
	}
	if !strings.Contains(string(out), "func (u *User) Greet() string") {
		t.Errorf("Greet method dropped:\n%s", out)
	}
	if !strings.Contains(string(out), `return "hi " + u.Name.Get()`) {
		t.Errorf("Greet body dropped:\n%s", out)
	}
}

// Package-level doc comments above the package clause survive splice.
func TestEmitTable_PreservesPackageComment(t *testing.T) {
	existing := []byte(`// Package models is hand-written documentation
// that the user added and expects to keep.
package models

import "example.com/garnish/widgets"

// User is the existing struct.
type User struct {
	Name widgets.Field[string] ` + "`" + `validate:""` + "`" + `
}
`)
	out, err := EmitTable(tableUser(), existing)
	if err != nil {
		t.Fatalf("EmitTable: %v", err)
	}
	if !strings.Contains(string(out), "Package models is hand-written documentation") {
		t.Errorf("package doc comment lost:\n%s", out)
	}
	if !strings.Contains(string(out), "Email widgets.Field[string]") {
		t.Errorf("new Email field missing — splice didn't replace struct:\n%s", out)
	}
}

// Adding a field via re-emit shows up in the output.
func TestEmitTable_AddField(t *testing.T) {
	first, err := EmitTable(tableUser(), nil)
	if err != nil {
		t.Fatalf("first emit: %v", err)
	}
	tbl := tableUser()
	tbl.Fields = append(tbl.Fields, models.TableField{Name: "Age", Type: "int", Validators: "min=0"})
	out, err := EmitTable(tbl, first)
	if err != nil {
		t.Fatalf("re-emit: %v", err)
	}
	src := string(out)
	if !strings.Contains(src, "Age") || !strings.Contains(src, "widgets.Field[int]") || !strings.Contains(src, `validate:"min=0"`) {
		t.Errorf("Age field missing or malformed:\n%s", src)
	}
}

// Removing a field via re-emit drops it from the struct.
func TestEmitTable_RemoveField(t *testing.T) {
	first, err := EmitTable(tableUser(), nil)
	if err != nil {
		t.Fatalf("first emit: %v", err)
	}
	tbl := tableUser()
	tbl.Fields = tbl.Fields[:1] // drop Email
	out, err := EmitTable(tbl, first)
	if err != nil {
		t.Fatalf("re-emit: %v", err)
	}
	if strings.Contains(string(out), "Email") {
		t.Errorf("Email field still present after removal:\n%s", out)
	}
	if !strings.Contains(string(out), "Name widgets.Field[string]") {
		t.Errorf("Name field dropped along with Email:\n%s", out)
	}
}

// User additions outside the struct (extra imports, additional types) are
// preserved through the splice.
func TestEmitTable_PreservesUserImportsAndTypes(t *testing.T) {
	existing := []byte(`package models

import (
	"fmt"

	"example.com/garnish/widgets"
)

type User struct {
	Name widgets.Field[string] ` + "`" + `validate:""` + "`" + `
}

// Helper is hand-written.
type Helper struct {
	x int
}

func (h *Helper) Stringify() string { return fmt.Sprintf("%d", h.x) }
`)
	out, err := EmitTable(tableUser(), existing)
	if err != nil {
		t.Fatalf("EmitTable: %v", err)
	}
	src := string(out)
	if !strings.Contains(src, `"fmt"`) {
		t.Errorf("user-added fmt import dropped:\n%s", src)
	}
	if !strings.Contains(src, "type Helper struct") {
		t.Errorf("user-added Helper type dropped:\n%s", src)
	}
	if !strings.Contains(src, "func (h *Helper) Stringify()") {
		t.Errorf("user-added Helper method dropped:\n%s", src)
	}
	if !strings.Contains(src, "Email widgets.Field[string]") {
		t.Errorf("designer's Email field missing:\n%s", src)
	}
}

// If the user removed the struct entirely from the file, re-emit re-adds
// it (so the file becomes valid again).
func TestEmitTable_StructAbsentRecreated(t *testing.T) {
	existing := []byte(`package models

import "example.com/garnish/widgets"

// Sentinel keeps this file valid Go.
var Sentinel widgets.Field[string]
`)
	out, err := EmitTable(tableUser(), existing)
	if err != nil {
		t.Fatalf("EmitTable: %v", err)
	}
	src := string(out)
	if !strings.Contains(src, "type User struct {") {
		t.Errorf("struct not re-added:\n%s", src)
	}
	if !strings.Contains(src, "var Sentinel widgets.Field[string]") {
		t.Errorf("user's Sentinel var dropped:\n%s", src)
	}
}

// Invalid identifiers are rejected by EmitTable (so SaveAll can skip them
// without corrupting the file).
func TestEmitTable_RejectsInvalidName(t *testing.T) {
	tbl := models.Table{Name: "lowercase"} // must start uppercase
	if _, err := EmitTable(tbl, nil); err == nil {
		t.Fatalf("expected error for lowercase struct name")
	}
	tbl.Name = "Has Space"
	if _, err := EmitTable(tbl, nil); err == nil {
		t.Fatalf("expected error for name with space")
	}
	tbl.Name = ""
	if _, err := EmitTable(tbl, nil); err == nil {
		t.Fatalf("expected error for empty name")
	}
}

// SaveAll writes one file per Table to disk and returns their paths.
func TestSaveAll_WritesFiles(t *testing.T) {
	dir := t.TempDir()
	doc := &models.Document{
		Tables: []models.Table{
			tableUser(),
			{Name: "Order", Fields: []models.TableField{{Name: "Total", Type: "int"}}},
		},
	}
	written, err := SaveAll(dir, doc)
	if err != nil {
		t.Fatalf("SaveAll: %v", err)
	}
	if len(written) != 2 {
		t.Fatalf("expected 2 files written, got %d: %v", len(written), written)
	}
	for _, name := range []string{"user.go", "order.go"} {
		path := filepath.Join(dir, name)
		body, err := os.ReadFile(path)
		if err != nil {
			t.Errorf("expected %s on disk: %v", name, err)
			continue
		}
		if !strings.Contains(string(body), "widgets.Field") {
			t.Errorf("%s doesn't contain widgets.Field:\n%s", name, body)
		}
	}
}

// SaveAll skips Tables whose Name isn't a valid Go identifier rather than
// erroring — partial saves shouldn't fail just because one Table is mid-rename.
func TestSaveAll_SkipsInvalidNames(t *testing.T) {
	dir := t.TempDir()
	doc := &models.Document{
		Tables: []models.Table{
			{Name: "lowercase"}, // skipped
			tableUser(),         // written
		},
	}
	written, err := SaveAll(dir, doc)
	if err != nil {
		t.Fatalf("SaveAll: %v", err)
	}
	if len(written) != 1 {
		t.Fatalf("expected 1 file written (User), got %d", len(written))
	}
	if !strings.HasSuffix(written[0], "user.go") {
		t.Errorf("expected user.go, got %s", written[0])
	}
}

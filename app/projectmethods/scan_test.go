package projectmethods

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"example.com/garnish/app/catalog"
)

func write(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestScan_CollectsAllCallables covers the core contract: all methods
// (exported and unexported) on named receiver types plus package-level
// functions are collected, including callables with return values; only test
// files are excluded. Methods are grouped by receiver name; package functions
// live under the empty-string key "".
func TestScan_CollectsAllCallables(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "designer.go"), `package pages
type Designer struct{}
func (d *Designer) HandleSave() {}
func (d *Designer) HandleSelect(idx int) {}
func (d *Designer) handleInternal() {} // unexported - included
func (d *Designer) HasError() error { return nil } // returns a value - included
func (d Designer) HandleSetTitle(title string) {} // value receiver, OK
`)
	write(t, filepath.Join(dir, "other.go"), `package pages
type Files struct{}
func (f *Files) HandleOpen(path string) {}
func TopLevel() {} // no receiver - included under ""
`)
	write(t, filepath.Join(dir, "designer_test.go"), `package pages
type T struct{}
func (T) ShouldBeSkipped() {}
`)

	got := Scan(dir)
	want := map[string][]catalog.MethodEntry{
		"Designer": {
			{Name: "HandleSave", ParamTypes: nil, File: "designer.go"},
			{Name: "HandleSelect", ParamTypes: []string{"int"}, File: "designer.go"},
			{Name: "HandleSetTitle", ParamTypes: []string{"string"}, File: "designer.go"},
			{Name: "HasError", ParamTypes: nil, File: "designer.go"},
			{Name: "handleInternal", ParamTypes: nil, File: "designer.go"},
		},
		"Files": {
			{Name: "HandleOpen", ParamTypes: []string{"string"}, File: "other.go"},
		},
		"": {
			{Name: "TopLevel", ParamTypes: nil, File: "other.go"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Scan:\n got %#v\nwant %#v", got, want)
	}
}

// TestScan_MultiNameParamFieldExpands covers `(a, b int)` — two ints,
// one per name. AST stores a single Field with two Names sharing one Type.
func TestScan_MultiNameParamFieldExpands(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "x.go"), `package pages
type X struct{}
func (x *X) HandlePair(a, b int) {}
func (x *X) HandleAnon(int, string) {} // unnamed params still count
`)
	got := Scan(dir)
	want := map[string][]catalog.MethodEntry{
		"X": {
			{Name: "HandleAnon", ParamTypes: []string{"int", "string"}, File: "x.go"},
			{Name: "HandlePair", ParamTypes: []string{"int", "int"}, File: "x.go"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Scan:\n got %#v\nwant %#v", got, want)
	}
}

// TestScan_QualifiedAndPointerTypesStringify confirms package-qualified
// and pointer parameter types stringify into a stable vocabulary the
// matcher can compare against signal ParamType strings.
func TestScan_QualifiedAndPointerTypesStringify(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "x.go"), `package pages
type X struct{}
func (x *X) HandleDoc(doc *models.Document) {}
func (x *X) HandleEvent(e CanvasEvent) {}
`)
	got := Scan(dir)
	want := map[string][]catalog.MethodEntry{
		"X": {
			{Name: "HandleDoc", ParamTypes: []string{"*models.Document"}, File: "x.go"},
			{Name: "HandleEvent", ParamTypes: []string{"CanvasEvent"}, File: "x.go"},
		},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Scan:\n got %#v\nwant %#v", got, want)
	}
}

func TestScan_EmptyDir(t *testing.T) {
	if got := Scan(""); len(got) != 0 {
		t.Errorf("Scan(\"\") = %v, want empty", got)
	}
	if got := Scan(t.TempDir()); len(got) != 0 {
		t.Errorf("Scan(empty-dir) = %v, want empty", got)
	}
}

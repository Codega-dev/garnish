package projectfuncs

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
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

// TestScan_GroupsNullaryFuncsByPackage covers the core contract: only
// top-level `func Name()` (no params, no results, no receiver) are
// collected, grouped by package, sorted and de-duplicated; test files,
// vendor/, and hidden dirs are skipped.
func TestScan_GroupsNullaryFuncsByPackage(t *testing.T) {
	root := t.TempDir()
	write(t, filepath.Join(root, "pages", "a.go"), `package pages
func Save() {}
func Refresh() {}
func WithArg(x int) {}      // has a param — excluded
func WithResult() error { return nil } // has a result — excluded
type T struct{}
func (T) Method() {}        // has a receiver — excluded
`)
	write(t, filepath.Join(root, "pages", "b.go"), `package pages
func Save() {}              // duplicate name — collapsed
func Another() {}
`)
	write(t, filepath.Join(root, "models", "m.go"), `package models
func Migrate() {}
`)
	write(t, filepath.Join(root, "pages", "a_test.go"), `package pages
func ShouldBeSkipped() {}
`)
	write(t, filepath.Join(root, "vendor", "x", "v.go"), `package x
func VendorFunc() {}
`)
	write(t, filepath.Join(root, ".hidden", "h.go"), `package h
func HiddenFunc() {}
`)

	got := Scan(root)
	want := map[string][]string{
		"pages":  {"Another", "Refresh", "Save"},
		"models": {"Migrate"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Scan:\n got %v\nwant %v", got, want)
	}
}

func TestScan_EmptyRoot(t *testing.T) {
	if got := Scan(""); len(got) != 0 {
		t.Errorf("Scan(\"\") = %v, want empty", got)
	}
}

package projectmethods

import (
	"path/filepath"
	"reflect"
	"testing"
)

// TestScanValueFuncs_MatchesContract covers the value-function contract:
// scalar params and one scalar result are collected (keyed by receiver,
// package funcs under ""), near-misses excluded, _test.go files skipped.
func TestScanValueFuncs_MatchesContract(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "titles.go"), `package pages
type Plugins struct{}
func cardTitle(name, version string, connected bool, status string) string { return "" } // package-level
func (p *Plugins) greeting() string { return "" }                                        // nullary method
func (p *Plugins) labeled(n string, v int) string { return "" }                          // method, mixed args
func (p *Plugins) count() int { return 0 }                                               // int result
func (p *Plugins) wrong(in chan int) string { return "" }                                // bad arg type
func (p *Plugins) multi() (string, error) { return "", nil }                             // two results
func (p *Plugins) void(name string) {}                                                   // void
func (p *Plugins) takesStruct(r struct{ X int }) string { return "" }                    // struct arg
func (p *Plugins) takesSlice(xs []string) string { return "" }                           // slice arg
func (p *Plugins) variadic(xs ...string) string { return "" }                            // variadic
`)
	write(t, filepath.Join(dir, "excluded_test.go"), `package pages
func SkipMe(x string) string { return x }
`)

	got := ScanValueFuncs(dir)
	want := []ValueFunc{
		{Recv: "", Name: "cardTitle", Args: []string{"string", "string", "bool", "string"}, Returns: "string"},
		{Recv: "Plugins", Name: "count", Args: nil, Returns: "int"},
		{Recv: "Plugins", Name: "greeting", Args: nil, Returns: "string"},
		{Recv: "Plugins", Name: "labeled", Args: []string{"string", "int"}, Returns: "string"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ScanValueFuncs:\n got %#v\nwant %#v", got, want)
	}
	if got := ScanValueFuncs(""); len(got) != 0 {
		t.Errorf("ScanValueFuncs(\"\") = %v, want empty", got)
	}
	if got := ScanValueFuncs(t.TempDir()); len(got) != 0 {
		t.Errorf("ScanValueFuncs(empty-dir) = %v, want empty", got)
	}
}

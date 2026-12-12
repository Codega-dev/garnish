package projectmethods

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// TestScanRowSources_MatchesContract covers the function-source contract: only
// nullary functions/methods returning data.PagedSource[data.Row] are collected
// (keyed by receiver; package funcs under ""). Near-misses — a param, a wrong
// return, a void func — are excluded, and _test.go files are skipped.
func TestScanRowSources_MatchesContract(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "variants.go"), `package widgets
import (
	"github.com/ricochet2200/glimmer/data"
	"github.com/ricochet2200/glimmer/inputs"
)
type Variants struct{}
func (v *Variants) FieldsSource() inputs.DataSource { return nil }          // Tree-compatible source
func (v *Variants) StyleSource() inputs.DataSource  { return nil }          // Tree-compatible source
func (v *Variants) LegacyContainer() data.PagedSource[data.Row] { return nil } // bare (Container-only)
func (v *Variants) NotASource() int { return 0 }                            // wrong return
func (v *Variants) TakesArg(x int) inputs.DataSource { return nil }          // has a param
func (v *Variants) WrongElem() data.PagedSource[data.Change[data.Row]] { return nil } // wrong type arg
func PackageSource() inputs.DataSource { return nil }                        // package-level, under ""
func Unrelated() {}                                                         // void
`)
	write(t, filepath.Join(dir, "excluded_test.go"), `package widgets
import "github.com/ricochet2200/glimmer/data"
type W struct{}
func (w *W) SkipMe() data.PagedSource[data.Row] { return nil }
`)

	got := ScanRowSources(dir)
	want := map[string][]string{
		"Variants": {"FieldsSource", "LegacyContainer", "StyleSource"},
		"":         {"PackageSource"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ScanRowSources:\n got %#v\nwant %#v", got, want)
	}
}

// TestScanPropertySources covers the PropertyGrid function-source contract:
// only nullary functions/methods whose sole result is inputs.PropertySource are
// collected (keyed by receiver; package funcs under ""), while a row source is
// left to ScanRowSources.
func TestScanPropertySources(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "inspector.go"), `package widgets
import "github.com/ricochet2200/glimmer/inputs"
type Inspector struct{}
func (in *Inspector) PropsSource() inputs.PropertySource { return nil }
func (in *Inspector) Rows() inputs.DataSource { return nil }
func Plain() inputs.PropertySource { return nil }
`)

	got := ScanPropertySources(dir)
	want := map[string][]string{
		"Inspector": {"PropsSource"},
		"":          {"Plain"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ScanPropertySources:\n got %#v\nwant %#v", got, want)
	}
	if got := ScanRowSources(dir); !reflect.DeepEqual(got, map[string][]string{"Inspector": {"Rows"}}) {
		t.Errorf("ScanRowSources:\n got %#v\nwant %#v", got, map[string][]string{"Inspector": {"Rows"}})
	}
}

// TestScanRowSourceColumns_ReadsLiterals covers the design-time schema scan:
// a `<Source>Columns` method/func returning a `[]inputs.TreeColumn` literal is
// read into FuncColumns (Title→Name, CellType carried); a computed Columns()
// (return of a field) is ignored, a bare "Columns" decl is ignored, and test
// files are skipped.
func TestScanRowSourceColumns_ReadsLiterals(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "variants.go"), `package widgets
import "github.com/ricochet2200/glimmer/inputs"
type Variants struct{}
func (v *Variants) FieldsSourceColumns() []inputs.TreeColumn {
	return []inputs.TreeColumn{
		{Title: "Show", ValueKind: "bool", Align: inputs.ColumnAlignCenter},
		{Title: "Name", Field: "label", Sizing: inputs.ColumnContent},
		{Title: "Value", Field: "value", CellType: "Chip"},
	}
}
func PackageSourceColumns() []inputs.TreeColumn {
	return []inputs.TreeColumn{{Title: "Only"}}
}
// computed — must be ignored (not a literal body)
type src struct{ cols []inputs.TreeColumn }
func (s *src) Columns() []inputs.TreeColumn { return s.cols }
`)
	write(t, filepath.Join(dir, "excluded_test.go"), `package widgets
import "github.com/ricochet2200/glimmer/inputs"
type W struct{}
func (w *W) SkipMeColumns() []inputs.TreeColumn { return []inputs.TreeColumn{{Title: "Nope"}} }
`)

	got := ScanRowSourceColumns(dir)
	want := map[string]map[string][]FuncColumn{
		"Variants": {"FieldsSource": {
			{Name: "Show", Kind: "bool"},
			{Name: "Name", Field: "label"},
			{Name: "Value", Field: "value", CellType: "Chip"},
		}},
		"": {"PackageSource": {{Name: "Only"}}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ScanRowSourceColumns:\n got %#v\nwant %#v", got, want)
	}
}

func TestScanRowSourceColumns_EmptyDir(t *testing.T) {
	if got := ScanRowSourceColumns(""); len(got) != 0 {
		t.Errorf("ScanRowSourceColumns(\"\") = %v, want empty", got)
	}
}

func TestScanRowSources_EmptyDir(t *testing.T) {
	if got := ScanRowSources(""); len(got) != 0 {
		t.Errorf("ScanRowSources(\"\") = %v, want empty", got)
	}
	if got := ScanRowSources(t.TempDir()); len(got) != 0 {
		t.Errorf("ScanRowSources(empty-dir) = %v, want empty", got)
	}
}

// TestScanRowSources_FindsOpenFileDialogTables guards the Configure data
// Function Call offering for the open-file dialog: both its tables are bound
// by calling OpenFileDialog.PlacesSource / FilesSource, so the package scan
// over glimmer's files dir must discover both under the OpenFileDialog
// receiver (with their <Source>Columns schemas). Skips when the glimmer
// checkout is not laid out beside garnish.
func TestScanRowSources_FindsOpenFileDialogTables(t *testing.T) {
	dir := "/mnt/c/Users/ricoc/Documents/src/glimmer-plan-task-5b462f88-22a/files"
	if st, err := os.Stat(dir); err != nil || !st.IsDir() {
		t.Skipf("glimmer checkout not beside garnish: %s", dir)
	}
	got := ScanRowSources(dir)
	have := map[string]bool{}
	for _, name := range got["OpenFileDialog"] {
		have[name] = true
	}
	for _, name := range []string{"PlacesSource", "FilesSource"} {
		if !have[name] {
			t.Errorf("ScanRowSources: OpenFileDialog missing %s, got %v", name, got["OpenFileDialog"])
		}
	}
	cols := ScanRowSourceColumns(dir)
	if got := cols["OpenFileDialog"]["PlacesSource"]; len(got) != 1 || got[0].Name != "Place" {
		t.Errorf("PlacesSource columns = %+v, want one Place column", got)
	}
	if got := cols["OpenFileDialog"]["FilesSource"]; len(got) != 3 || got[0].Name != "Name" || got[1].Name != "Size" || got[2].Name != "Modified" {
		t.Errorf("FilesSource columns = %+v, want Name/Size/Modified columns", got)
	}
}

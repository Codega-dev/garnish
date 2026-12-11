package projectstructs

import (
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
)

// TestRoundTrip_WriteScanProducesEquivalentStruct guards the
// "schema-table commit writes; next Scan reads the same shape" loop
// the Data tab relies on. We emit a fully-populated ProjectStruct
// covering every v1 type + a validator tag + a garnish binding tag,
// scan it back, and assert field-for-field equality (ignoring FilePath,
// which is implementation-set on the read side).
func TestRoundTrip_WriteScanProducesEquivalentStruct(t *testing.T) {
	root := t.TempDir()

	original := ProjectStruct{
		Package: "models",
		Name:    "Customer",
		Fields: []ProjectStructField{
			{Name: "Name", Type: "string", Validations: []string{"required", "min=2"}, ColumnBind: "Name", DisplayBind: "TextInput"},
			{Name: "Age", Type: "int", Validations: []string{"gte=0", "lte=120"}, ColumnBind: "Age", DisplayBind: "NumberInput"},
			{Name: "Score", Type: "float64", Validations: []string{"gte=0"}, ColumnBind: "Score", DisplayBind: "NumberInput"},
			{Name: "Active", Type: "bool", ColumnBind: "Active", DisplayBind: "Checkbox"},
			{Name: "Tint", Type: "color.RGBA", ColumnBind: "Tint", DisplayBind: "ColorField"},
		},
	}

	if err := WriteStruct(root, original); err != nil {
		t.Fatalf("WriteStruct: %v", err)
	}

	// File lands under <root>/models/customer.go.
	want := filepath.Join(root, "models", "customer.go")
	if _, err := os.Stat(want); err != nil {
		t.Fatalf("expected emitted file at %s: %v", want, err)
	}

	scanned := Scan(root)
	if len(scanned) != 1 {
		t.Fatalf("Scan: want exactly 1 struct, got %d (%v)", len(scanned), scanned)
	}
	got := scanned[0]

	if got.Package != original.Package || got.Name != original.Name {
		t.Errorf("pkg/name: want %s.%s, got %s.%s", original.Package, original.Name, got.Package, got.Name)
	}
	if len(got.Fields) != len(original.Fields) {
		t.Fatalf("field count: want %d, got %d (%+v)", len(original.Fields), len(got.Fields), got.Fields)
	}
	for i := range original.Fields {
		want := original.Fields[i]
		have := got.Fields[i]
		if want.Name != have.Name || want.Type != have.Type {
			t.Errorf("field %d: want %s %s, got %s %s", i, want.Name, want.Type, have.Name, have.Type)
		}
		if !reflect.DeepEqual(want.Validations, have.Validations) && !(len(want.Validations) == 0 && len(have.Validations) == 0) {
			t.Errorf("field %d %s validations: want %v, got %v", i, want.Name, want.Validations, have.Validations)
		}
		if want.ColumnBind != have.ColumnBind {
			t.Errorf("field %d %s column: want %q, got %q", i, want.Name, want.ColumnBind, have.ColumnBind)
		}
		if want.DisplayBind != have.DisplayBind {
			t.Errorf("field %d %s display: want %q, got %q", i, want.Name, want.DisplayBind, have.DisplayBind)
		}
	}
}

// TestWriteStruct_IdempotentReemitsByteIdentical guards the "schema-
// table commits on every keystroke" path — re-running WriteStruct with
// the same ProjectStruct must not change the file bytes. Otherwise the
// dirty-tab indicator would flip on every keystroke and lose its signal.
func TestWriteStruct_IdempotentReemitsByteIdentical(t *testing.T) {
	root := t.TempDir()
	s := ProjectStruct{
		Package: "models",
		Name:    "Order",
		Fields: []ProjectStructField{
			{Name: "ID", Type: "int", Validations: []string{"required"}},
			{Name: "When", Type: "time.Time"},
		},
	}
	if err := WriteStruct(root, s); err != nil {
		t.Fatalf("WriteStruct first call: %v", err)
	}
	first, err := os.ReadFile(filepath.Join(root, "models", "order.go"))
	if err != nil {
		t.Fatalf("read after first write: %v", err)
	}
	if err := WriteStruct(root, s); err != nil {
		t.Fatalf("WriteStruct second call: %v", err)
	}
	second, _ := os.ReadFile(filepath.Join(root, "models", "order.go"))
	if string(first) != string(second) {
		t.Errorf("re-emitting the same ProjectStruct produced different bytes\n--- first ---\n%s\n--- second ---\n%s", first, second)
	}
}

// TestScan_SkipsTestFiles confirms the scope: a struct in a _test.go
// is excluded so test fixtures don't appear in the data-binding picker.
// Test files are skipped at the file-extension level regardless of
// which directory is being scanned.
func TestScan_SkipsTestFiles(t *testing.T) {
	dir := t.TempDir()
	files := map[string]string{
		"real.go":      "package models\n\ntype Real struct { Name string }\n",
		"skip_test.go": "package models\n\ntype Skipped struct { Name string }\n",
	}
	for rel, src := range files {
		full := filepath.Join(dir, rel)
		if err := os.WriteFile(full, []byte(src), 0o644); err != nil {
			t.Fatalf("write %s: %v", full, err)
		}
	}
	names := make([]string, 0, 2)
	for _, s := range Scan(dir) {
		names = append(names, s.Name)
	}
	sort.Strings(names)
	if len(names) != 1 || names[0] != "Real" {
		t.Errorf("Scan results: want [Real], got %v", names)
	}
}

// TestScan_MissingDirYieldsEmpty confirms that scanning a directory
// that doesn't exist yet (the brand-new-project case before the user
// has created any structs) returns an empty slice rather than
// erroring. The designer relies on this when it scans models/ on a
// project that has not yet emitted any.
func TestScan_MissingDirYieldsEmpty(t *testing.T) {
	got := Scan(filepath.Join(t.TempDir(), "nonexistent"))
	if len(got) != 0 {
		t.Errorf("Scan of missing dir: want empty, got %v", got)
	}
}

// TestScan_ParsesValidationAndBindingTags confirms the tag parser
// reads back validator/v10 tags and the garnish column/display picks
// — the only data path the Data tab uses to pre-fill the schema row.
func TestScan_ParsesValidationAndBindingTags(t *testing.T) {
	root := t.TempDir()
	src := "package models\n\n" +
		"type Customer struct {\n" +
		"\tEmail string `validate:\"required,email\" garnish:\"column=Email,display=TextInput\"`\n" +
		"}\n"
	full := filepath.Join(root, "models", "customer.go")
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(full, []byte(src), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	got := Scan(root)
	if len(got) != 1 || len(got[0].Fields) != 1 {
		t.Fatalf("Scan: want 1 struct/1 field, got %+v", got)
	}
	f := got[0].Fields[0]
	if !reflect.DeepEqual(f.Validations, []string{"required", "email"}) {
		t.Errorf("validations: want [required email], got %v", f.Validations)
	}
	if f.ColumnBind != "Email" || f.DisplayBind != "TextInput" {
		t.Errorf("garnish tag: want column=Email display=TextInput, got column=%q display=%q", f.ColumnBind, f.DisplayBind)
	}
}

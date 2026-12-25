package mutantoverlay

import (
	"os"
	"path/filepath"
	"testing"

	"example.com/garnish/app/bugfeed"
)

// Stage writes the payload only when the base still matches; Revert removes
// only what Stage wrote. The refusal cases are the point: a drifted base or
// a hand-written file at the mutant path must stop the operation, not the
// developer's work.
func TestStageAndRevert(t *testing.T) {
	root := t.TempDir()
	base := []byte("package inputs\n")
	if err := os.WriteFile(filepath.Join(root, "switch.go"), base, 0o644); err != nil {
		t.Fatal(err)
	}
	m := bugfeed.Mutant{
		Title:      "t",
		Path:       "switch.go",
		MutantFile: "inputs/switch_mut_focusmissing.go",
		MutantSrc:  "package inputs\n// is a REVIEW MUTANT\n",
		BaseHash:   hashContent(base),
	}
	if err := Stage(root, m); err != nil {
		t.Fatalf("Stage: %v", err)
	}
	raw, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(m.MutantFile)))
	if err != nil || string(raw) != m.MutantSrc {
		t.Fatalf("staged content = %q, %v", raw, err)
	}
	if got, err := Present(root); err != nil || len(got) != 1 || got[0] != m.MutantFile {
		t.Fatalf("Present = %v, %v", got, err)
	}
	if err := Revert(root, m); err != nil {
		t.Fatalf("Revert: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, filepath.FromSlash(m.MutantFile))); !os.IsNotExist(err) {
		t.Fatal("mutant file should be gone after revert")
	}
}

func TestStageRefusesDriftedBase(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "switch.go"), []byte("package inputs\n// moved on\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := bugfeed.Mutant{
		Title:      "t",
		Path:       "switch.go",
		MutantFile: "inputs/switch_mut_x.go",
		MutantSrc:  "package inputs\n// is a REVIEW MUTANT\n",
		BaseHash:   "sha256:deadbeef",
	}
	if err := Stage(root, m); err == nil {
		t.Fatal("Stage should refuse a drifted base")
	}
}

func TestRevertRefusesForeignFile(t *testing.T) {
	root := t.TempDir()
	dst := filepath.Join(root, "inputs")
	if err := os.MkdirAll(dst, 0o755); err != nil {
		t.Fatal(err)
	}
	foreign := filepath.Join(dst, "switch_mut_x.go")
	if err := os.WriteFile(foreign, []byte("package inputs\n// hand-written\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := bugfeed.Mutant{Title: "t", MutantFile: "inputs/switch_mut_x.go"}
	if err := Revert(root, m); err == nil {
		t.Fatal("Revert should refuse a file without the marker")
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Fatal("foreign file must survive a refused revert")
	}
}

// Refusal tests: paths outside the checkout, non-mutant names, base outside.
func refusalMutant() bugfeed.Mutant {
	return bugfeed.Mutant{Title: "t", Path: "switch.go", MutantFile: "inputs/switch_mut_x.go", MutantSrc: "package inputs\n// is a REVIEW MUTANT\n", BaseHash: "sha256:deadbeef"}
}

func TestStage_RefusesPathOutsideCheckout(t *testing.T) {
	root := t.TempDir()
	m := refusalMutant()
	m.MutantFile = "../outside_mut_x.go"
	if err := Stage(root, m); err == nil {
		t.Fatal("Stage accepted a path outside the checkout")
	}
	m.MutantFile = "/abs/switch_mut_x.go"
	if err := Stage(root, m); err == nil {
		t.Fatal("Stage accepted an absolute path")
	}
}

func TestStage_RefusesNonMutantName(t *testing.T) {
	root := t.TempDir()
	m := refusalMutant()
	m.MutantFile = "inputs/switch.go"
	if err := Stage(root, m); err == nil {
		t.Fatal("Stage accepted a non-mutant name")
	}
}

func TestStage_RefusesBasePathOutsideCheckout(t *testing.T) {
	root := t.TempDir()
	m := refusalMutant()
	m.Path = "../base.go"
	if err := Stage(root, m); err == nil {
		t.Fatal("Stage accepted a base path outside the checkout")
	}
}

func TestRevert_RefusesPathOutsideCheckout(t *testing.T) {
	root := t.TempDir()
	m := bugfeed.Mutant{Title: "t", MutantFile: "../outside_mut_x.go"}
	if err := Revert(root, m); err == nil {
		t.Fatal("Revert accepted a path outside the checkout")
	}
	m.MutantFile = "inputs/plain.go"
	if err := Revert(root, m); err == nil {
		t.Fatal("Revert accepted a non-mutant name")
	}
}

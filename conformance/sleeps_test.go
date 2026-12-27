package conformance

import (
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// sleepsInTestsCeiling is the number of time.Sleep calls allowed in the
// repository's *_test.go files. It began at 190 and must only go down;
// polling loops use internal/testwait and deliberate timing checks carry
// their own reason.
const sleepsInTestsCeiling = 42

// TestSleepsInTestsCeiling counts time.Sleep call sites in the repository's
// Go test files and fails when the count rises above the ceiling.
func TestSleepsInTestsCeiling(t *testing.T) {
	t.Parallel()
	needle := "time." + "Sleep("
	count := 0
	err := filepath.WalkDir("..", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", "vendor":
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(d.Name(), "_test.go") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		count += strings.Count(string(raw), needle)
		return nil
	})
	if err != nil {
		t.Fatalf("walk repository: %v", err)
	}
	if count > sleepsInTestsCeiling {
		t.Fatalf("time.Sleep calls in _test.go files = %d, ceiling %d; wait on a condition with internal/testwait instead", count, sleepsInTestsCeiling)
	}
	t.Logf("time.Sleep calls in _test.go files = %d (ceiling %d)", count, sleepsInTestsCeiling)
}

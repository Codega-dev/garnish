package catalog

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// imports.go is garnish's only guarantee that every glimmer widget package is
// linked before the catalog is read, and omitting one fails silently: the
// palette simply lacks those widgets, nothing errors, and a bug filed against
// one can never badge. glimmer/datetime shipped a whole picker family that was
// invisible here for exactly that reason, and charts was reachable only
// because one page happened to use it.
//
// Same gate as glimmer's cmd/catalogsnapshot-gen: the list is checked against
// the tree rather than trusted.
func TestEveryRegisteringPackageIsImported(t *testing.T) {
	src, err := os.ReadFile("imports.go")
	if err != nil {
		t.Fatalf("read imports.go: %v", err)
	}
	imported := string(src)

	// The glimmer checkout is garnish's replace-directive sibling.
	const widgetDirs = "../../../glimmer"
	entries, err := os.ReadDir(widgetDirs)
	if err != nil {
		t.Fatalf("read %s (is ../glimmer checked out?): %v", widgetDirs, err)
	}

	var missing []string
	found := 0
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if !registersAWidget(t, filepath.Join(widgetDirs, e.Name())) {
			continue
		}
		found++
		if !strings.Contains(imported, `_ "github.com/ricochet2200/glimmer/`+e.Name()+`"`) {
			missing = append(missing, e.Name())
		}
	}

	if found == 0 {
		t.Fatal("no glimmer package registers catalog widgets — this test is asserting nothing")
	}
	if len(missing) > 0 {
		t.Errorf("%d glimmer package(s) register widgets but are not blank-imported here, "+
			"so the designer's catalog silently lacks them: %s\n"+
			"Add `_ \"github.com/ricochet2200/glimmer/<pkg>\"` to imports.go.",
			len(missing), strings.Join(missing, ", "))
	}
}

// registersAWidget reports whether any non-test Go file in dir calls
// catalog.Register.
func registersAWidget(t *testing.T, dir string) bool {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(dir, "*.go"))
	if err != nil {
		t.Fatalf("glob %s: %v", dir, err)
	}
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		data, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("read %s: %v", f, err)
		}
		if strings.Contains(string(data), "catalog.Register(") {
			return true
		}
	}
	return false
}

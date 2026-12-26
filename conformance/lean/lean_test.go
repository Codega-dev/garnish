package lean

import "testing"

// TestDesignerImportsNamesTheChain: a designer package is reported with the
// imports that reach it, a package below one counts, and a neighbour whose
// name only starts the same does not.
func TestDesignerImportsNamesTheChain(t *testing.T) {
	const m = module + "/"
	got := DesignerImports(m+"lean", map[string][]string{
		m + "lean":              {m + "app/collab", m + "app/modelsize", "fmt"},
		m + "app/collab":        {m + "app/models/goread"},
		m + "app/models/goread": {"go/parser"},
	})
	want := "lean -> app/collab -> app/models/goread"
	if len(got) != 1 || got[0] != want {
		t.Errorf("DesignerImports = %q, want [%q]", got, want)
	}
	if got := DesignerImports(m+"lean", map[string][]string{m + "lean": {"fmt"}}); len(got) != 0 {
		t.Errorf("a clean closure reported %q", got)
	}
}

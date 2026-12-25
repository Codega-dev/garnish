package docpage

import "testing"

// TestIsBinaryFile: the explorer blocklist hides binary files and keeps
// editable ones (including extensionless text and SVG).
func TestIsBinaryFile(t *testing.T) {
	t.Parallel() // pure extension check against an immutable blocklist
	binary := []string{"logo.png", "Logo.PNG", "app.wasm", "archive.zip", "font.ttf", "doc.pdf", "data.sqlite3", "lib.so"}
	for _, n := range binary {
		if !isBinaryFile(n) {
			t.Errorf("%q should be treated as binary (hidden)", n)
		}
	}
	editable := []string{"notes.md", "main.go", "page.gdoc", "config.json", "README", "Makefile", ".gitignore", "icon.svg", "notes.txt"}
	for _, n := range editable {
		if isBinaryFile(n) {
			t.Errorf("%q should be editable (visible)", n)
		}
	}
}

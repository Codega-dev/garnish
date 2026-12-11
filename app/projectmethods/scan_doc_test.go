package projectmethods

import (
	"os"
	"path/filepath"
	"testing"
)

// The picker can only say what a handler does if the scan carries it: each
// entry gets the first sentence of its doc comment and the file it lives in.
func TestScan_CapturesDocSynopsisAndFile(t *testing.T) {
	dir := t.TempDir()
	src := `package p

// onAdd inserts a blank person row. It scrolls the new row into
// view and focuses the name cell.
func (d *People) onAdd() {}

func (d *People) undocumented() {}

// exportCSV writes the current rows to a CSV file.
func exportCSV() {}
`
	if err := os.WriteFile(filepath.Join(dir, "people.go"), []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}

	byRecv := Scan(dir)
	find := func(recv, name string) (doc, file string) {
		for _, m := range byRecv[recv] {
			if m.Name == name {
				return m.Doc, m.File
			}
		}
		t.Fatalf("%s.%s not scanned", recv, name)
		return "", ""
	}

	doc, file := find("People", "onAdd")
	if doc != "onAdd inserts a blank person row." {
		t.Errorf("synopsis = %q; want the first sentence, flattened to one line", doc)
	}
	if file != "people.go" {
		t.Errorf("file = %q", file)
	}
	if doc, _ := find("People", "undocumented"); doc != "" {
		t.Errorf("an uncommented func must scan with an empty Doc, got %q", doc)
	}
	if doc, _ := find("", "exportCSV"); doc != "exportCSV writes the current rows to a CSV file." {
		t.Errorf("package func synopsis = %q", doc)
	}
}

func TestFirstSentence(t *testing.T) {
	for in, want := range map[string]string{
		"":                         "",
		"Does a thing.":            "Does a thing.",
		"Does a thing. Then more.": "Does a thing.",
		"Multi\nline no\nperiod":   "Multi line no period",
		"Ends without period":      "Ends without period",
		"v1.2 compatible. Extra.":  "v1.2 compatible.", // a period inside a word doesn't end the sentence
	} {
		if got := firstSentence(in); got != want {
			t.Errorf("firstSentence(%q) = %q, want %q", in, got, want)
		}
	}
}

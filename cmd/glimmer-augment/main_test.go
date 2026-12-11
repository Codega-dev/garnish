package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
)

func newReg() *catalog.Registry {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	return reg
}

func readManifest(t *testing.T, dir, stem string) Manifest {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(dir, stem, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}

// A page with a Container and a Toolbar yields every other registered
// variant of each (read from the registry), and each output re-parses to a
// document whose edited node carries the new variant.
func TestVariantEditsCountAndReparse(t *testing.T) {
	reg := newReg()
	out := t.TempDir()
	src := filepath.Join("testdata", "probe.glimmer.go")
	var buf bytes.Buffer
	if err := run(&buf, reg, []string{src}, out, 0, []string{"light", "dark"}, []string{"600x700"}); err != nil {
		t.Fatal(err)
	}
	// The fixture pins Container=Filled; its unpinned Toolbar reads back as a Toolbar node; the Label
	// and Button are unpinned, so every registered variant of theirs is a
	// distinct edit. Expected counts come from the registry, not a list.
	count := func(base, cur string) int {
		n := 0
		for _, vi := range catalog.VariantsInfo(base) {
			if vi.Name != cur {
				n++
			}
		}
		return n
	}
	want := count("Container", "Filled") + count("Toolbar", "") + count("Label", defaultVariant("Label")) + count("Button", defaultVariant("Button"))
	if count("Container", "Filled") == 0 || count("Toolbar", "") == 0 {
		t.Fatal("fixture needs variant-bearing Container and Toolbar")
	}
	m := readManifest(t, out, "probe")
	var variants, renders int
	for _, e := range m.Entries {
		if e.Edit.Kind == "variant" {
			variants++
			built, err := os.ReadFile(filepath.Join(out, "probe", e.File))
			if err != nil {
				t.Fatal(err)
			}
			doc, drops, err := goread.ParseSourceWithDrops(src, built, reg)
			if err != nil || len(drops) > 0 {
				t.Fatalf("%s: err=%v drops=%v", e.File, err, drops)
			}
			n := findNode(&doc.Root, e.Edit.ID)
			if n == nil || currentVariant(n) != e.Edit.To {
				t.Fatalf("%s does not carry %+v", e.File, e.Edit)
			}
		} else {
			renders++
			if e.File != "" {
				t.Errorf("render edit %+v has a file", e)
			}
		}
	}
	if variants != want {
		t.Errorf("variant edits = %d, want %d (the registry's other variants)\n%s", variants, want, buf.String())
	}
	if renders != 2 { // dark + 600x700
		t.Errorf("render edits = %d, want 2", renders)
	}
}

// A file the parser drops statements from is skipped with the reason and
// writes nothing.
func TestDroppedStatementSkipsFile(t *testing.T) {
	out := t.TempDir()
	var buf bytes.Buffer
	if err := run(&buf, newReg(), []string{filepath.Join("testdata", "dropper.glimmer.go")}, out, 0, nil, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(buf.String(), "skip\t") || !strings.Contains(buf.String(), "dropped") {
		t.Fatalf("want a skip with a drop reason, got %q", buf.String())
	}
	if _, err := os.Stat(filepath.Join(out, "dropper")); err == nil {
		t.Error("a skipped file must write no output")
	}
}

// -max picks the same subset on every run and a subset of the full set.
func TestMaxIsDeterministic(t *testing.T) {
	reg := newReg()
	src := filepath.Join("testdata", "probe.glimmer.go")
	pick := func() []Edit {
		out := t.TempDir()
		var buf bytes.Buffer
		if err := run(&buf, reg, []string{src}, out, 3, nil, nil); err != nil {
			t.Fatal(err)
		}
		var es []Edit
		for _, e := range readManifest(t, out, "probe").Entries {
			es = append(es, e.Edit)
		}
		return es
	}
	a, b := pick(), pick()
	if len(a) != 3 {
		t.Fatalf("got %d edits, want 3", len(a))
	}
	for i := range a {
		if a[i] != b[i] {
			t.Fatalf("run %d differs: %+v vs %+v", i, a[i], b[i])
		}
	}
}

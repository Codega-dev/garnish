package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writePage(t *testing.T, name, src string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

const cleanSrc = `package widgets

import "github.com/ricochet2200/glimmer/inputs"

func (clean *Clean) Build() {
	title := inputs.NewLabel("title", "Hello")
	clean.AddChild(title)
}
`

func TestRunPassesCleanPage(t *testing.T) {
	path := writePage(t, "clean.glimmer.go", cleanSrc)
	var out, errb bytes.Buffer
	if code := run([]string{"-anchors", "title:Label", path}, &out, &errb); code != 0 {
		t.Fatalf("run = %d, want 0\nstdout: %s\nstderr: %s", code, out.String(), errb.String())
	}
	if !strings.Contains(out.String(), "GATE: PASSED") {
		t.Errorf("stdout = %q, want GATE: PASSED", out.String())
	}
}

func TestRunContractFindings(t *testing.T) {
	path := writePage(t, "clean.glimmer.go", cleanSrc)
	cases := []struct {
		name    string
		anchors string
		want    string
	}{
		{"missing", "nope:Label", `CONTRACT FAIL: anchor "nope" missing`},
		{"wrong type", "title:Button", `CONTRACT FAIL: anchor "title" is Label, want Button`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			if code := run([]string{"-anchors", c.anchors, path}, &out, &errb); code != 1 {
				t.Fatalf("run = %d, want 1\nstdout: %s\nstderr: %s", code, out.String(), errb.String())
			}
			if !strings.Contains(out.String(), c.want) {
				t.Errorf("stdout = %q, want substring %q", out.String(), c.want)
			}
		})
	}
}

func TestRunClippedPageFails(t *testing.T) {
	const src = `package widgets

import (
	"github.com/ricochet2200/glimmer/inputs"
)

func (clipped *Clipped) Build() {
	box := inputs.NewContainer("box")
	box.SetFixedSize(9, 100)
	box.OverflowX = inputs.OverflowHidden
	combo := inputs.NewComboBox("combo", []string{"One", "Two"})
	box.AddChild(combo)
	clipped.AddChild(box)
}
`
	path := writePage(t, "clipped.glimmer.go", src)
	var out, errb bytes.Buffer
	if code := run([]string{path}, &out, &errb); code != 1 {
		t.Fatalf("run = %d, want 1\nstdout: %s\nstderr: %s", code, out.String(), errb.String())
	}
	if !strings.Contains(out.String(), "PAGECHECK clipping") {
		t.Errorf("stdout = %q, want a PAGECHECK line", out.String())
	}
}

func TestRunUsageAndParseErrors(t *testing.T) {
	path := writePage(t, "clean.glimmer.go", cleanSrc)
	bad := writePage(t, "broken.glimmer.go", "package widgets\n\nfunc (broken *Broken) Build() {\n")

	cases := []struct {
		name string
		args []string
	}{
		{"bad anchors", []string{"-anchors", "no-colon", path}},
		{"unparsed file", []string{bad}},
		{"no path", []string{"-anchors", "title:Label"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			if code := run(c.args, &out, &errb); code != 2 {
				t.Fatalf("run = %d, want 2\nstdout: %s\nstderr: %s", code, out.String(), errb.String())
			}
			if errb.Len() == 0 {
				t.Errorf("expected an error message on stderr")
			}
		})
	}
}

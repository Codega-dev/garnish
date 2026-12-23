package main

import (
	"bytes"
	"errors"
	"flag"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/models"
	"github.com/ricochet2200/glimmer/theme"
)

const testPageSrc = `package widgets

import "github.com/ricochet2200/glimmer/inputs"

func (sample *Sample) Build() {
	title := inputs.NewLabel("title", "Hello print")
	sample.AddChild(title)
}
`

func writeTestFile(t *testing.T, name, src string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func runTest(t *testing.T, args ...string) error {
	t.Helper()
	old := theme.Active()
	t.Cleanup(func() { theme.SetTheme(old) })
	return run(args, os.Args[0], os.Stderr)
}

func TestRunWritesPDF(t *testing.T) {
	page := writeTestFile(t, "sample.glimmer.go", testPageSrc)
	out := filepath.Join(t.TempDir(), "x.pdf")
	if err := runTest(t, "-o", out, page); err != nil {
		t.Fatalf("run: %v", err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(b, []byte("%PDF-")) {
		t.Fatalf("output does not start with %%PDF-: %q", b[:min(len(b), 8)])
	}
}

func TestRunWritesVectorPDF(t *testing.T) {
	page := writeTestFile(t, "sample.glimmer.go", testPageSrc)
	out := filepath.Join(t.TempDir(), "x.pdf")
	if err := runTest(t, "-o", out, "-vector", page); err != nil {
		t.Fatalf("run -vector: %v", err)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.HasPrefix(b, []byte("%PDF-")) {
		t.Fatalf("vector output does not start with %%PDF-: %q", b[:min(len(b), 8)])
	}
}

func TestRunWritesPNGAtA4Size(t *testing.T) {
	page := writeTestFile(t, "sample.glimmer.go", testPageSrc)
	dir := t.TempDir()
	if err := runTest(t, "-o", filepath.Join(dir, "x.png"), page); err != nil {
		t.Fatalf("run: %v", err)
	}
	f, err := os.Open(filepath.Join(dir, "x-001.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	if w, h := img.Bounds().Dx(), img.Bounds().Dy(); w != 794 || h != 1123 {
		t.Fatalf("PNG size = %dx%d, want A4 794x1123", w, h)
	}
}

func TestRunWidthFlagChangesSheetWidth(t *testing.T) {
	page := writeTestFile(t, "sample.glimmer.go", testPageSrc)
	dir := t.TempDir()
	if err := runTest(t, "-o", filepath.Join(dir, "x.png"), "-w", "300", page); err != nil {
		t.Fatalf("run -w: %v", err)
	}
	f, err := os.Open(filepath.Join(dir, "x-001.png"))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	img, err := png.Decode(f)
	if err != nil {
		t.Fatal(err)
	}
	// PageW = content width (300) + left/right margins (48 each).
	if w := img.Bounds().Dx(); w != 396 {
		t.Fatalf("PNG width with -w 300 = %d, want 396", w)
	}
}

func TestRunParseErrorLeavesNoOutput(t *testing.T) {
	broken := writeTestFile(t, "broken.glimmer.go", "package widgets\n\nfunc (broken *Broken) Build() {\n")
	out := filepath.Join(t.TempDir(), "x.pdf")
	if err := runTest(t, "-o", out, broken); err == nil {
		t.Fatal("run on unparsed file returned nil error")
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatalf("output file exists after parse failure (stat err = %v)", err)
	}
}

func TestSplitExt(t *testing.T) {
	cases := []struct {
		in, base, ext string
	}{
		{"out/page.png", "out/page", ".png"},
		{"out/page.pdf", "out/page", ".pdf"},
		{"page", "page", ".png"},
		{"dir/a.b/c.png", "dir/a.b/c", ".png"},
	}
	for _, c := range cases {
		base, ext := splitExt(c.in)
		if base != c.base || ext != c.ext {
			t.Errorf("splitExt(%q) = (%q, %q), want (%q, %q)", c.in, base, ext, c.base, c.ext)
		}
	}
}

func TestSplitExtOnly(t *testing.T) {
	cases := []struct{ in, want string }{
		{"out/page.png", ".png"},
		{"out/page.PDF", ".PDF"},
		{"page", ""},
		{"dir/page", ""},
	}
	for _, c := range cases {
		if got := splitExtOnly(c.in); got != c.want {
			t.Errorf("splitExtOnly(%q) = %q, want %q", c.in, got, c.want)
		}
	}
}

func TestTabLabels(t *testing.T) {
	cases := []struct {
		name  string
		props map[string]any
		want  string
	}{
		{"string slice", map[string]any{"tabLabels": []string{"One", "Two"}}, "One,Two"},
		{"interface slice", map[string]any{"tabLabels": []interface{}{"One", "Two"}}, "One,Two"},
		{"missing", map[string]any{}, ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := strings.Join(tabLabels(&models.NodeJSON{Props: c.props}), ",")
			if got != c.want {
				t.Errorf("tabLabels = %q, want %q", got, c.want)
			}
		})
	}
}

func TestRunHelp(t *testing.T) {
	var errb bytes.Buffer
	err := run([]string{"-h"}, "print-pdf", &errb)
	if !errors.Is(err, flag.ErrHelp) {
		t.Fatalf("run -h error = %v, want flag.ErrHelp", err)
	}
	got := errb.String()
	if !strings.Contains(got, "Usage of print-pdf:") {
		t.Errorf("stderr = %q, want the usage header", got)
	}
	for _, name := range []string{"-o", "-w", "-dark", "-footer", "-vector"} {
		if !strings.Contains(got, name) {
			t.Errorf("stderr = %q, want flag name %q", got, name)
		}
	}
}

func TestRunUndefinedFlag(t *testing.T) {
	var errb bytes.Buffer
	err := run([]string{"-nope"}, "print-pdf", &errb)
	if !errors.Is(err, errFlagParse) || errb.Len() == 0 {
		t.Fatalf("run -nope error = %v, want the flag-parse error with usage on stderr (%q)", err, errb.String())
	}
	got := errb.String()
	if !strings.Contains(got, "flag provided but not defined: -nope") {
		t.Errorf("stderr = %q, want the flag package's error", got)
	}
	if !strings.Contains(got, "Usage of print-pdf:") {
		t.Errorf("stderr = %q, want the usage header", got)
	}
}

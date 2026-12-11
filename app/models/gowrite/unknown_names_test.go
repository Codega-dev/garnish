package gowrite

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
	"example.com/garnish/app/sourcetrip"
)

// unknownNamesSeed is the file a refused save must leave byte-identical.
const unknownNamesSeed = `package main

import "github.com/ricochet2200/glimmer/core"

type UN struct{ *core.BaseWidget }

func (un *UN) Build() {}
`

// saveRefused saves doc over a seeded file and returns the error, failing the
// test if the save succeeded or touched the file.
func saveRefused(t *testing.T, doc *models.Document) string {
	t.Helper()
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	path := filepath.Join(t.TempDir(), "un.glimmer.go")
	if err := os.WriteFile(path, []byte(unknownNamesSeed), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	err := Save(path, doc, reg)
	if err == nil {
		got, _ := os.ReadFile(path)
		t.Fatalf("Save succeeded, want a refusal; wrote:\n%s", got)
	}
	got, rerr := os.ReadFile(path)
	if rerr != nil {
		t.Fatalf("read back: %v", rerr)
	}
	if !bytes.Equal(got, []byte(unknownNamesSeed)) {
		t.Fatalf("a refused save changed the file:\n%s", got)
	}
	// The sibling scaffold runs after the write; a refusal must skip it too.
	if _, serr := os.Stat(filepath.Join(filepath.Dir(path), "un.go")); serr == nil {
		t.Errorf("a refused save scaffolded the sibling")
	}
	return err.Error()
}

func wantAll(t *testing.T, msg string, parts ...string) {
	t.Helper()
	for _, p := range parts {
		if !strings.Contains(msg, p) {
			t.Errorf("error %q does not mention %q", msg, p)
		}
	}
}

// TestSaveRefusesUnknownColorToken: a Chip whose Fill names a token no theme
// defines is refused, naming the widget, field and value and listing valid
// tokens; the file on disk stays as it was.
func TestSaveRefusesUnknownColorToken(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Chip", ID: "chip1",
		Props: map[string]interface{}{"text": "Label", "Fill": "token:Theme/Tertiary"}})
	msg := saveRefused(t, doc)
	wantAll(t, msg, `"chip1"`, "Fill", "Tertiary", "Primary", "fix it before saving")
}

// TestSaveRefusesUnknownEnum: an enum spelling no option names is refused,
// listing the field's options.
func TestSaveRefusesUnknownEnum(t *testing.T) {
	doc := models.New()
	doc.AddChild("root", models.NodeJSON{Type: "Chip", ID: "chip1",
		Props: map[string]interface{}{"text": "Label", "Color": "Tertiary"}})
	msg := saveRefused(t, doc)
	wantAll(t, msg, `"chip1"`, "field Color", `"Tertiary"`,
		"WidgetColorPrimary", "WidgetColorSuccess", "WidgetColorError", "WidgetColorDefault")
}

// TestSaveRefusesUnknownColorRefAndStyleToken: a *color.RGBA slot holding an
// unresolvable ref, and a render-style BackgroundColorToken naming no token,
// are both refused (each was written verbatim and resolved to nothing at run
// time).
func TestSaveRefusesUnknownColorRefAndStyleToken(t *testing.T) {
	ref := models.New()
	ref.AddChild("root", models.NodeJSON{Type: "Separator", ID: "sep1",
		Props: map[string]interface{}{"Color": "token:Theme/Nope"}})
	wantAll(t, saveRefused(t, ref), `"sep1"`, "field Color", "token:Theme/Nope")

	style := models.New()
	style.AddChild("root", models.NodeJSON{Type: "Container", ID: "box1",
		Props: map[string]interface{}{sourcetrip.StyleKey: map[string]interface{}{"background": "token:Theme/Nope"}}})
	wantAll(t, saveRefused(t, style), `"box1"`, "BackgroundColorToken", "token:Theme/Nope")

	both := models.New()
	both.AddChild("root", models.NodeJSON{Type: "Separator", ID: "sep1",
		Props: map[string]interface{}{"Color": "token:Theme/Nope"}})
	both.AddChild("root", models.NodeJSON{Type: "Container", ID: "box1",
		Props: map[string]interface{}{sourcetrip.StyleKey: map[string]interface{}{"background": "token:Theme/Nope"}}})
	wantAll(t, saveRefused(t, both), `"sep1"`, "and 1 more")
}

// TestReadThenSaveDoesNotDrop: a source with an unknown ColorValue token reads
// (the reader keeps the value as spelled) and the save refuses it, instead of
// writing a file missing that line.
func TestReadThenSaveDoesNotDrop(t *testing.T) {
	const src = `package main

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

type UN struct{ *core.BaseWidget }

func (un *UN) Build() {
	chip1 := inputs.NewChip("chip1", "Label")
	chip1.Fill = theme.ColorValue{Token: "Tertiary"}
	un.AddChild(chip1)
}
`
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	path := filepath.Join(t.TempDir(), "un.glimmer.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatalf("seed: %v", err)
	}
	doc, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("Parse: %v", err)
	}
	err = Save(path, doc, reg)
	if err == nil {
		got, _ := os.ReadFile(path)
		t.Fatalf("Save succeeded; the Tertiary line must be refused, not dropped:\n%s", got)
	}
	wantAll(t, err.Error(), `"chip1"`, "Fill", "Tertiary")
	got, _ := os.ReadFile(path)
	if string(got) != src {
		t.Fatalf("a refused save changed the file:\n%s", got)
	}
}

// TestValidValuesStillSave guards against false positives: every .glimmer.go
// under pages/ and cards/ (refscreens included, read only) parses and emits
// with zero InvalidValues.
func TestValidValuesStillSave(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	var files []string
	for _, dir := range []string{"../../../pages", "../../../cards"} {
		_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() && strings.HasSuffix(p, ".glimmer.go") {
				files = append(files, p)
			}
			return nil
		})
	}
	if len(files) == 0 {
		t.Fatal("no .glimmer.go files found under pages/ and cards/")
	}
	for _, path := range files {
		doc, err := goread.Parse(path, reg)
		if err != nil {
			t.Errorf("%s: Parse: %v", path, err)
			continue
		}
		if err := checkInvalidValues(reg, doc); err != nil {
			t.Errorf("%s: %v", path, err)
			continue
		}
		if _, err := Build(path, doc, reg, PackageNameFor(path)); err != nil {
			t.Errorf("%s: Build: %v", path, err)
		}
	}
}

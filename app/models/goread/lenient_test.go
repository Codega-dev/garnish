package goread

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/sourcetrip"
)

// lenientProbeFiles stages a host .glimmer.go plus a sibling defining the
// probe constructor in a temp dir, returning the host path.
func lenientProbeFiles(t *testing.T, hostSrc string) string {
	t.Helper()
	dir := t.TempDir()
	sibling := `package probehost

func NewLenientProbeWidget() int { return 0 }
`
	if err := os.WriteFile(filepath.Join(dir, "probe_widget.go"), []byte(sibling), 0o644); err != nil {
		t.Fatal(err)
	}
	hostPath := filepath.Join(dir, "lenient_probe_host.glimmer.go")
	if err := os.WriteFile(hostPath, []byte(hostSrc), 0o644); err != nil {
		t.Fatal(err)
	}
	return hostPath
}

const lenientProbeHost = `package probehost

import "github.com/ricochet2200/glimmer/layout"

func (h *LenientProbeHost) Build() {
	h.SetLayout(layout.NewVerticalLayout(8))
	w := NewLenientProbeWidget()
	h.AddChild(w)
}
`

// TestParseLenient_IsParse pins the single parse path: a same-package call
// the catalog does not know is an opaque node under Parse and ParseLenient
// alike, with no stub registered into the catalog.
func TestParseLenient_IsParse(t *testing.T) {
	hostPath := lenientProbeFiles(t, lenientProbeHost)
	for name, parse := range map[string]func(string, *catalog.Registry) (*models.Document, error){
		"Parse": Parse, "ParseLenient": ParseLenient,
	} {
		reg := catalog.New()
		doc, err := parse(hostPath, reg)
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		if len(doc.Root.Children) != 1 || doc.Root.Children[0].Type != sourcetrip.OpaqueType {
			t.Fatalf("%s: expected one opaque child, got %+v", name, doc.Root.Children)
		}
		if reg.LookupByConstructor("NewLenientProbeWidget") != nil {
			t.Errorf("%s registered a catalog entry for the opaque callee", name)
		}
	}
}

// TestParseLenient_TypoStillErrors pins that leniency never masks a
// misspelled constructor: with no sibling defining the name, both entry
// points fail with the unknown-constructor error.
func TestParseLenient_TypoStillErrors(t *testing.T) {
	hostPath := lenientProbeFiles(t, strings.Replace(lenientProbeHost, "NewLenientProbeWidget()", "NewLenientProbeWidgt()", 1))
	for name, parse := range map[string]func(string, *catalog.Registry) (interface{}, error){
		"Parse": func(p string, r *catalog.Registry) (interface{}, error) { return Parse(p, r) },
		"ParseLenient": func(p string, r *catalog.Registry) (interface{}, error) {
			return ParseLenient(p, r)
		},
	} {
		if _, err := parse(hostPath, catalog.New()); err == nil {
			t.Errorf("%s unexpectedly succeeded on a typo'd constructor", name)
		} else if !strings.Contains(err.Error(), `no catalog entry registered for constructor "NewLenientProbeWidgt"`) {
			t.Errorf("%s error = %v, want the unknown-constructor message", name, err)
		}
	}
}

// TestParseLenient_QualifiedStillErrors pins that a qualified pkg.NewX call
// never takes the same-package stub path, even when a sibling defines NewX:
// the constructor lives in another package, so this directory cannot vouch
// for it.
func TestParseLenient_QualifiedStillErrors(t *testing.T) {
	hostPath := lenientProbeFiles(t, strings.Replace(lenientProbeHost, "w := NewLenientProbeWidget()", "w := probehost.NewLenientProbeWidget()", 1))
	if _, err := ParseLenient(hostPath, catalog.New()); err == nil {
		t.Fatal("ParseLenient unexpectedly succeeded on a qualified constructor")
	} else if !strings.Contains(err.Error(), "no catalog entry registered for constructor") {
		t.Fatalf("ParseLenient error = %v, want the unknown-constructor message", err)
	}
}

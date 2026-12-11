package sourcetrip_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/projectwidgets"
	"github.com/ricochet2200/glimmer/inputs"
)

func overflowSrc(body string) string {
	return `package pages

import (
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
)

type Box struct {
	*core.BaseWidget
}

// Build lays out this widget's initial child tree.
func (box *Box) Build() {
	Container1 := inputs.NewContainer("Container1")
` + body + `	box.AddChild(Container1)
}
`
}

func overflowRoundTrip(t *testing.T, src string) (*models.Document, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "box.glimmer.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("goread.Parse: %v", err)
	}
	out, err := gowrite.Build(path, doc, reg, "pages")
	if err != nil {
		t.Fatalf("gowrite.Build: %v", err)
	}
	return doc, string(out)
}

func containerProps(doc *models.Document) map[string]any {
	for _, c := range doc.Root.Children {
		if c.ID == "Container1" {
			return c.Props
		}
	}
	return nil
}

func TestUnsetOverflowStaysUnset(t *testing.T) {
	src := overflowSrc("\tContainer1.SetFixedSize(0, 160)\n")
	doc, out := overflowRoundTrip(t, src)
	for _, k := range []string{"OverflowX", "OverflowY"} {
		if v, ok := containerProps(doc)[k]; ok {
			t.Errorf("unset %s parsed as %v", k, v)
		}
	}
	if strings.Contains(out, "Overflow") {
		t.Errorf("a no-op save wrote an Overflow line:\n%s", out)
	}
	if out != src {
		t.Errorf("not byte-identical:\n%s", out)
	}
	c := inputs.NewContainer("c")
	c.SetFixedSize(0, 160)
	if c.OverflowY != inputs.OverflowDefault || c.EffectiveOverflowY() != inputs.OverflowAuto {
		t.Errorf("fixed container: OverflowY=%v effective=%v", c.OverflowY, c.EffectiveOverflowY())
	}
}

func TestExplicitVisibleOnFixedSurvives(t *testing.T) {
	_, out := overflowRoundTrip(t, overflowSrc("\tContainer1.SetFixedSize(0, 160)\n\tContainer1.OverflowY = inputs.OverflowVisible\n"))
	if !strings.Contains(out, "Container1.OverflowY = inputs.OverflowVisible") {
		t.Errorf("explicit Visible dropped:\n%s", out)
	}
}

func TestOverflowDefaultLiteralReads(t *testing.T) {
	doc, _ := overflowRoundTrip(t, overflowSrc("\tContainer1.OverflowY = inputs.OverflowDefault\n"))
	v, ok := containerProps(doc)["OverflowY"]
	if !ok {
		t.Fatalf("OverflowDefault literal did not read: %v", containerProps(doc))
	}
	if s, _ := v.(string); !strings.HasSuffix(s, "OverflowDefault") {
		t.Errorf("OverflowY read as %v, want OverflowDefault", v)
	}
}

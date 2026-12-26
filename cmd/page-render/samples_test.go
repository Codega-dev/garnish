package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/projectwidgets"
	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

const samplesPage = `package pages

import (
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/layout"
	"github.com/ricochet2200/glimmer/theme"
)

func (probe *Probe) Build() {
	probe.SetLayout(layout.NewVerticalLayout(theme.Active().Tokens.Space(2)))
	people_tree := inputs.NewTree("people-tree")
	people_tree.SetColumns([]inputs.TreeColumn{inputs.TreeColumn{Title: "Person"}, inputs.TreeColumn{Title: "Role"}, inputs.TreeColumn{Title: "Source"}})
	probe.AddChild(people_tree)
	body := inputs.NewLabel("probe-body", "Hello")
	probe.AddChild(body)
}
`

func writeSamplesFile(t *testing.T, body string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "samples.json")
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func materializeSamplesPage(t *testing.T) core.Widget {
	t.Helper()
	theme.SetTheme(themes.Light())
	src := writeTempPage(t, "probe.glimmer.go", samplesPage)
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.Parse(src, reg)
	if err != nil {
		t.Fatal(err)
	}
	var ws []placed
	root := materialize(reg, &doc.Root, &ws)
	if root == nil {
		t.Fatal("materialize returned nil for the samples page root")
	}
	return root
}

// The named Tree shows the given rows — padded to the column count — and
// PreviewTree leaves it alone, so none of the placeholder texts appear.
func TestSamplesFillNamedTree(t *testing.T) {
	root := materializeSamplesPage(t)
	samples := writeSamplesFile(t, `{"people-tree": [["Sam Iyer", "Editor", "Entra sync"], ["Lee Park", "Viewer", "Request 412"], ["Al Noa"]]}`)
	if err := applySamples(root, samples); err != nil {
		t.Fatal(err)
	}
	core.PreviewTree(root)

	tree, ok := core.FindByID(root, "people-tree").(*inputs.Tree)
	if !ok {
		t.Fatal("no people-tree Tree in the materialized page")
	}
	nodes := tree.VisibleNodes()
	if len(nodes) != 3 {
		t.Fatalf("people-tree has %d visible rows, want 3", len(nodes))
	}
	want := [][]string{
		{"Sam Iyer", "Editor", "Entra sync"},
		{"Lee Park", "Viewer", "Request 412"},
		{"Al Noa", "", ""},
	}
	placeholders := map[string]bool{}
	for _, title := range []string{"Person", "Role", "Source"} {
		for i := 1; i <= 3; i++ {
			placeholders[title+" "+string(rune('0'+i))] = true
		}
	}
	for i, n := range nodes {
		if n.Label != want[i][0] {
			t.Errorf("row %d Label = %q, want %q", i, n.Label, want[i][0])
		}
		if len(n.Texts) != len(want[i]) {
			t.Fatalf("row %d Texts = %v, want %v", i, n.Texts, want[i])
		}
		for j, text := range n.Texts {
			if text != want[i][j] {
				t.Errorf("row %d Texts[%d] = %q, want %q", i, j, text, want[i][j])
			}
			if placeholders[text] {
				t.Errorf("row %d still shows placeholder text %q", i, text)
			}
		}
		if len(n.Cells) != len(want[i]) {
			t.Fatalf("row %d has %d cells, want %d", i, len(n.Cells), len(want[i]))
		}
		for j, cell := range n.Cells {
			lbl, ok := cell.(*inputs.Label)
			if !ok {
				t.Fatalf("row %d cell %d is %T, want *inputs.Label", i, j, cell)
			}
			if lbl.Text != want[i][j] {
				t.Errorf("row %d cell %d text = %q, want %q", i, j, lbl.Text, want[i][j])
			}
		}
	}

	// The same file through the full render path succeeds.
	img, _, err := renderPageWithSamples(writeTempPage(t, "probe.glimmer.go", samplesPage), 640, 400, samples)
	if err != nil {
		t.Fatal(err)
	}
	if b := img.Bounds(); b.Dx() != 640 || b.Dy() != 400 {
		t.Fatalf("image is %v, want 640x400", b)
	}
}

// An id naming no widget — or a widget that is not a Tree, Table or List —
// fails with the samples: refusal and no picture.
func TestSamplesUnknownIDFails(t *testing.T) {
	src := writeTempPage(t, "probe.glimmer.go", samplesPage)
	for _, tc := range []struct {
		name, body, want string
	}{
		{"unknown", `{"nope": [["x"]]}`, `samples: no Tree, Table or List with id "nope"`},
		{"not a tree", `{"probe-body": [["x"]]}`, `samples: no Tree, Table or List with id "probe-body"`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			theme.SetTheme(themes.Light())
			_, _, err := renderPageWithSamples(src, 640, 400, writeSamplesFile(t, tc.body))
			if err == nil {
				t.Fatal("renderPageWithSamples succeeded, want failure")
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not contain %q", err, tc.want)
			}
		})
	}
}

// A row wider than the Tree's columns fails with the samples: refusal.
func TestSamplesTooManyCellsFails(t *testing.T) {
	theme.SetTheme(themes.Light())
	src := writeTempPage(t, "probe.glimmer.go", samplesPage)
	samples := writeSamplesFile(t, `{"people-tree": [["Sam Iyer", "Editor", "Entra sync", "Extra"]]}`)
	_, _, err := renderPageWithSamples(src, 640, 400, samples)
	if err == nil {
		t.Fatal("renderPageWithSamples succeeded, want failure")
	}
	want := `samples: row 1 of "people-tree" has 4 cells, the tree has 3 columns`
	if !strings.Contains(err.Error(), want) {
		t.Fatalf("error %q does not contain %q", err, want)
	}
}

// A file that is not the required JSON shape fails with a samples: error.
func TestSamplesMalformedJSONFails(t *testing.T) {
	theme.SetTheme(themes.Light())
	src := writeTempPage(t, "probe.glimmer.go", samplesPage)
	for _, body := range []string{
		`not json`,
		`[["x"]]`,
		`{"people-tree": ["not a row"]}`,
		`{"people-tree": [[1, 2]]}`,
		`null`,
	} {
		if _, _, err := renderPageWithSamples(src, 640, 400, writeSamplesFile(t, body)); err == nil || !strings.HasPrefix(err.Error(), "samples:") {
			t.Errorf("samples %s: error = %v, want a samples: prefix", body, err)
		}
	}
}

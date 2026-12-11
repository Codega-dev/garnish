package gqlsource

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/render"
	"github.com/ricochet2200/glimmer/timefmt"
)

// fixClock pins the source's clock to 2026-11-20 12:00 UTC for the test.
func fixClock(t *testing.T) time.Time {
	t.Helper()
	fixed := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	old := clock
	clock = func() time.Time { return fixed }
	t.Cleanup(func() { clock = old })
	return fixed
}

func cellLabelText(t *testing.T, row inputs.Row, i int) string {
	t.Helper()
	l, ok := row.Cells[i].(*inputs.Label)
	if !ok {
		t.Fatalf("cell %d = %T, want *inputs.Label", i, row.Cells[i])
	}
	return l.Text
}

func detected(t *testing.T, raw string) timefmt.Value {
	t.Helper()
	v, ok := timefmt.Detect(raw)
	if !ok {
		t.Fatalf("%q does not detect as a time", raw)
	}
	return v
}

func TestRowFromNode_FormatsTimestampLabelsOnly(t *testing.T) {
	now := fixClock(t)
	const raw = "2025-11-12T15:04:05.838457Z"
	fields := []Field{
		{Name: "title"},
		{Name: "createdAt"},
		{Name: "dueOn", Column: inputs.TreeColumn{CellType: "date"}},
		{Name: "seenAt", Column: inputs.TreeColumn{CellType: "datetime"}},
		{Name: "note"},
		{Name: "when", Column: inputs.TreeColumn{CellType: "text"}},
		{Name: "gone"},
		{Name: ""},
		{Name: "state", Column: inputs.TreeColumn{CellType: "Dropdown"}},
		{Name: "go", Column: inputs.TreeColumn{CellType: "Button"}},
	}
	node := map[string]any{
		"id": "r1", "title": "v2026-11", "createdAt": raw, "dueOn": raw, "seenAt": raw,
		"note": "met on 2025-11-12 for lunch", "when": raw, "gone": nil,
		"state": "open", "go": "x",
	}
	row := rowFromNode(fields, node)
	v := detected(t, raw)
	want := map[int]string{
		0: "v2026-11",
		1: timefmt.Auto(v, now),
		2: timefmt.FormatDate(v, now),
		3: timefmt.FormatDateTime(v, now),
		4: "met on 2025-11-12 for lunch",
		5: raw, // another cell type: raw, unchanged
		6: "",
	}
	for i, w := range want {
		if got := cellLabelText(t, row, i); got != w {
			t.Errorf("cell %d = %q, want %q", i, got, w)
		}
		if id := row.Cells[i].(*inputs.Label).ID(); id != cellID("r1", i) {
			t.Errorf("cell %d id = %q, want %q", i, id, cellID("r1", i))
		}
	}
	if !strings.HasPrefix(want[2], "Nov 12, 2025") || want[2] == want[3] || !strings.HasPrefix(want[3], want[2]) {
		t.Errorf("date %q / datetime %q: want the date, then date plus time", want[2], want[3])
	}
	for _, i := range []int{7, 8, 9} {
		if row.Cells[i] != nil {
			t.Errorf("cell %d = %v, want nil (hook-rendered column)", i, row.Cells[i])
		}
	}
	if row.Texts[1] != raw || row.Texts[2] != raw || row.Texts[3] != raw || row.Texts[6] != "" {
		t.Errorf("Texts = %q, want raw values", row.Texts)
	}
	if row.Label != "v2026-11" {
		t.Errorf("Label = %q, want the raw first field", row.Label)
	}
	if row.Record["createdAt"] != raw {
		t.Errorf("Record createdAt = %v, want raw", row.Record["createdAt"])
	}
}

func TestRowFromNode_NonTimeTextUnchanged(t *testing.T) {
	fixClock(t)
	fields := []Field{{Name: "a"}, {Name: "b", Column: inputs.TreeColumn{CellType: "datetime"}}}
	for _, s := range []string{"2026", "v2026-11", "Shipped on 2026-11-12 after review", "12"} {
		row := rowFromNode(fields, map[string]any{"id": "k", "a": s, "b": s})
		if cellLabelText(t, row, 0) != s || cellLabelText(t, row, 1) != s {
			t.Errorf("%q changed: %q / %q", s, cellLabelText(t, row, 0), cellLabelText(t, row, 1))
		}
	}
}

func TestRowFromNode_TimeTimeValue(t *testing.T) {
	now := fixClock(t)
	at := time.Date(2025, 11, 12, 15, 4, 5, 0, time.UTC)
	row := rowFromNode([]Field{{Name: "a"}}, map[string]any{"id": "k", "a": at})
	if got, want := cellLabelText(t, row, 0), timefmt.Auto(detected(t, at.Format(time.RFC3339)), now); got != want {
		t.Errorf("time.Time cell = %q, want %q", got, want)
	}
}

// The hierarchical source builds its rows through rowFromNode too.
func TestHierarchical_RowsFormatTimestamps(t *testing.T) {
	now := fixClock(t)
	const raw = "2025-11-12T15:04:05Z"
	srv := gqlServer(t, func(*http.Request, gqlRequest) (string, int) {
		return listJSON("requirements", `{"id":"r1","title":"Req","parentId":"comp","childCount":0,"createdAt":"`+raw+`"}`), 200
	})
	cfg := hierConfig(srv.URL, false)
	cfg.Fields = append(cfg.Fields, Field{Name: "createdAt"})
	roots, err := fetchH(t, NewHierarchical(cfg), "", 0, 0)
	if err != nil || len(roots.Items) != 1 {
		t.Fatalf("roots = %v, %v", roots.Items, err)
	}
	row := roots.Items[0]
	if got, want := cellLabelText(t, row, 1), timefmt.Auto(detected(t, raw), now); got != want {
		t.Errorf("hierarchical cell = %q, want %q", got, want)
	}
	if row.Texts[1] != raw {
		t.Errorf("Texts[1] = %q, want raw", row.Texts[1])
	}
}

// treeCellTexts bolts rows onto a Tree and returns every Label text it builds.
func treeCellTexts(t *testing.T, editable bool, cols []inputs.TreeColumn, rows []inputs.Row) []string {
	t.Helper()
	tree := inputs.NewTree("t")
	tree.Editable = editable
	tree.SetColumns(cols)
	root := &inputs.TreeNode{Label: "root", Expanded: true}
	for _, r := range rows {
		root.Children = append(root.Children, &inputs.TreeNode{
			Label: r.Label, Texts: r.Texts, Cells: r.Cells, Record: r.Record,
		})
	}
	tree.HideRoot = true
	tree.SetRoot(root)
	tree.Base().Measure(render.Constraints{MaxW: 900, MaxH: 600})
	tree.Base().Layout(render.Rect{W: 900, H: 600})
	tree.Draw(core.NewOffscreenSurface(900, 600)) // cells are built as rows draw
	var out []string
	var walk func(w core.Widget)
	walk = func(w core.Widget) {
		if l, ok := w.(*inputs.Label); ok {
			out = append(out, l.Text)
		}
		for _, c := range w.Children() {
			walk(c)
		}
	}
	walk(tree)
	return out
}

// A read-only Tree shows the source's Labels; an editable one builds its own
// from the raw Texts and formats them. Both show the same text.
func TestTree_BoundTimeColumnAgreesEditableOrNot(t *testing.T) {
	fixClock(t)
	const raw = "2020-11-12T12:00:00Z" // another year: the Tree's own clock agrees with ours
	fields := []Field{{Name: "title"}, {Name: "createdAt"}}
	cols := []inputs.TreeColumn{{Title: "Title"}, {Title: "Created"}}
	row := rowFromNode(fields, map[string]any{"id": "r1", "title": "Doc", "createdAt": raw})
	want := timefmt.Auto(detected(t, raw), time.Now())
	if strings.Contains(want, "2020-") {
		t.Fatalf("expected a formatted form, got %q", want)
	}
	for _, editable := range []bool{false, true} {
		got := treeCellTexts(t, editable, cols, []inputs.Row{row})
		found := false
		for _, s := range got {
			if s == raw {
				t.Errorf("editable=%v: raw timestamp shown in %q", editable, got)
			}
			found = found || s == want
		}
		if !found {
			t.Errorf("editable=%v: texts %q lack %q", editable, got, want)
		}
		t.Logf("editable=%v time column text: %q", editable, want)
	}
}

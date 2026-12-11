package cards

import (
	"testing"

	"github.com/ricochet2200/glimmer/core"
	"github.com/ricochet2200/glimmer/render"
)

func testBindOptions() []BindOption {
	return []BindOption{
		{Value: "name", Label: "name", TypeChip: "text"},
		{Value: "owner", Label: "owner", TypeChip: "text"},
		{Value: "budget", Label: "budget", TypeChip: "number"},
	}
}

// Seeding the row while a wizard rebuilds must never read as an author edit.
func TestBindRow_SeedNeverPublishes(t *testing.T) {
	b := NewBindRow("test-bind-seed")
	published := 0
	b.SubscribeChanged(func(string) { published++ })
	b.SetRole("Heading")
	b.SetOptions(testBindOptions())
	b.SetSelected("name")
	b.SetProvenance(BindProvSeeded)
	b.SetMismatch(false)
	if published != 0 {
		t.Fatalf("seeding published %d times, want 0", published)
	}
	if got := b.Selected(); got != "name" {
		t.Fatalf("selected = %q, want %q", got, "name")
	}
}

// A menu pick publishes once and upgrades provenance to explicit.
func TestBindRow_PickPublishesExplicit(t *testing.T) {
	b := NewBindRow("test-bind-pick")
	b.SetOptions(testBindOptions())
	b.SetSelected("owner")
	b.SetProvenance(BindProvSeeded)
	var got []string
	b.SubscribeChanged(func(v string) { got = append(got, v) })
	b.pick("budget")
	if len(got) != 1 || got[0] != "budget" {
		t.Fatalf("picks = %v, want [budget]", got)
	}
	if b.seedProv != BindProvExplicit {
		t.Fatal("pick must upgrade provenance to explicit")
	}
	if b.Selected() != "budget" {
		t.Fatalf("selected = %q, want budget", b.Selected())
	}
}

// A binding whose field vanished from the source is kept and marked,
// never cleared behind the author.
func TestBindRow_UnknownKeptAndMarked(t *testing.T) {
	b := NewBindRow("test-bind-unknown")
	b.SetOptions(testBindOptions())
	b.SetSelected("deleted_field")
	if got := b.Selected(); got != "deleted_field" {
		t.Fatalf("unknown pick dropped: selected = %q", got)
	}
	if b.value == nil || b.chip == nil || b.prov == nil {
		t.Fatal("row is missing a bound control")
	}
	if _, _, unknown := b.labelFor("deleted_field"); !unknown {
		t.Fatal("deleted_field should resolve as unknown")
	}
}

// Known picks resolve their display label and type chip.
func TestBindRow_KnownResolvesLabelAndChip(t *testing.T) {
	b := NewBindRow("test-bind-label")
	b.SetOptions(testBindOptions())
	b.SetSelected("name")
	if got := b.Selected(); got != "name" {
		t.Fatalf("selected = %q, want name", got)
	}
	label, chip, unknown := b.labelFor("name")
	if unknown || label != "name" || chip != "text" {
		t.Fatalf("labelFor = (%q, %q, %v), want (name, text, false)", label, chip, unknown)
	}
	b.SetSelected("")
	if got := b.Selected(); got != "" {
		t.Fatalf("selected = %q, want empty (none-entry)", got)
	}
}

// A required Outlined row and an optional Bare row lay out to the same
// height: the row box carries one fixed inner padding whatever the variant.
func TestBindRow_RequiredAndOptionalRowsShareHeight(t *testing.T) {
	required := NewBindRow("test-bind-height-required")
	required.SetVariant(BindRowOutlined)
	required.SetRequired(true)
	required.SetOptions(testBindOptions())
	required.SetSelected("name")
	bare := NewBindRow("test-bind-height-optional")
	bare.SetVariant(BindRowBare)
	bare.SetOptions(testBindOptions())
	bare.SetSelected("name")
	for _, row := range []*BindRow{required, bare} {
		row.Layout(render.Rect{W: 480, H: row.Measure(render.Constraints{MaxW: 480}).H})
	}
	if required.Bounds().H != bare.Bounds().H {
		t.Fatalf("row heights differ: required Outlined=%d, optional Bare=%d",
			required.Bounds().H, bare.Bounds().H)
	}
}

// Every row's value starts at the same x whatever the role text or the
// value length, and the menu button hugs the row's right end.
func TestBindRow_ValueColumnIsTheSameInEveryRow(t *testing.T) {
	roles := []string{"Heading", "Card title", "Assignees"}
	values := []string{"title", "— none —", "a long field name"}
	rows := make([]*BindRow, len(roles))
	for i := range roles {
		row := NewBindRow("test-bind-col")
		row.SetRole(roles[i])
		if values[i] == "— none —" {
			row.SetOptions(testBindOptions())
			row.SetSelected("")
		} else {
			row.SetOptions([]BindOption{{Value: values[i], Label: values[i], TypeChip: "text"}})
			row.SetSelected(values[i])
		}
		row.Layout(render.Rect{W: 480, H: row.Measure(render.Constraints{MaxW: 480}).H})
		rows[i] = row
	}
	valueX := func(row *BindRow) int {
		w := core.FindByID(row, "bind-value")
		if w == nil {
			t.Fatal("bind-value is missing")
		}
		return w.Bounds().X
	}
	menuRight := func(row *BindRow) int {
		w := core.FindByID(row, "bind-menu")
		if w == nil {
			t.Fatal("bind-menu is missing")
		}
		return w.Bounds().X + w.Bounds().W
	}
	firstX, firstRight := valueX(rows[0]), menuRight(rows[0])
	for i, row := range rows {
		if got := valueX(row); got != firstX {
			t.Fatalf("row %d (%q): value x = %d, want %d", i, roles[i], got, firstX)
		}
		if got := menuRight(row); got != firstRight {
			t.Fatalf("row %d (%q): menu right edge = %d, want %d", i, roles[i], got, firstRight)
		}
		if rowRight := row.Bounds().X + row.Bounds().W; firstRight > rowRight {
			t.Fatalf("row %d (%q): menu right edge %d is beyond the row's right edge %d",
				i, roles[i], firstRight, rowRight)
		}
	}
}

// The role/value divider is gone: no separator id remains in the row.
func TestBindRow_HasNoSeparator(t *testing.T) {
	row := NewBindRow("test-bind-nosep")
	if w := core.FindByID(row, "bind-sep"); w != nil {
		t.Fatalf("bind-sep is still in the row: %T %q", w, w.ID())
	}
}

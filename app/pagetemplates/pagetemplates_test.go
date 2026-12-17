package pagetemplates

import (
	"flag"
	"fmt"
	"image"
	"os"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/pagegen"
	"github.com/ricochet2200/glimmer/theme"
	"github.com/ricochet2200/glimmer/themes"
)

func TestMain(m *testing.M) {
	// With no theme installed every token is its zero value and the page draws
	// transparent on transparent: the render reports success and produces a
	// blank image. The render assertions below would pass vacuously without
	// this line.
	theme.SetTheme(themes.Light())
	code := m.Run()
	if code == 0 && gateBudgetApplies() {
		if v := gateBudgetVerdict(gateRuns.Load(), len(All()), testing.Short()); v != "" {
			fmt.Fprintln(os.Stderr, "FAIL: pagetemplates short-tier gate budget: "+v)
			code = 1
		}
	}
	os.Exit(code)
}

// gateBudgetApplies reports whether this run's gate count is comparable to the
// budget: fuzzing and -count above one repeat tests without bound.
func gateBudgetApplies() bool {
	return !fuzzing() && flag.Lookup("test.count").Value.String() == "1"
}

// inkFraction is the share of pixels that differ from the most common colour —
// a rough "is anything actually drawn here" measure. A blank page scores 0.
func inkFraction(img *image.RGBA) float64 {
	counts := map[uint32]int{}
	b := img.Bounds()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, a := img.At(x, y).RGBA()
			counts[uint32(r>>8)<<24|uint32(g>>8)<<16|uint32(bl>>8)<<8|uint32(a>>8)]++
		}
	}
	total := b.Dx() * b.Dy()
	most := 0
	for _, n := range counts {
		if n > most {
			most = n
		}
	}
	if total == 0 {
		return 0
	}
	return float64(total-most) / float64(total)
}

// TestCorpusInstantiates is the gate that keeps the corpus honest as it grows:
// every registered template must resolve with no gaps and survive pagegen's
// emit / read-back / render proof. A template that cannot do that would ship as
// a card offering a page the designer then fails to open.
func TestCorpusInstantiates(t *testing.T) {
	all := All()
	if len(all) == 0 {
		t.Fatal("no templates registered")
	}
	for _, tmpl := range all {
		t.Run(tmpl.ID, func(t *testing.T) {
			fix := gateFixture(t, tmpl.ID)
			inst := fix.inst
			if inst == nil {
				t.Fatal(fix.err)
			}
			for _, g := range fix.gaps {
				t.Errorf("unresolved gap: %s", g)
			}
			if len(inst.Slots) != len(tmpl.Slots) {
				t.Errorf("got %d bound slots, template declares %d — a slot resolved to no nodes",
					len(inst.Slots), len(tmpl.Slots))
			}
			for _, sb := range inst.Slots {
				if len(sb.Targets) == 0 {
					t.Errorf("slot %q has no targets", sb.Slot.Name)
				}
			}
			if fix.err != nil {
				t.Fatal(fix.err)
			}

			// Rendering without error is not the same as rendering anything:
			// a page whose widgets all collapse to nothing still "succeeds".
			img, err := renderGate(fix.reg, inst.Page)
			if err != nil {
				t.Fatalf("render: %v", err)
			}
			if ink := inkFraction(img); ink < 0.01 {
				t.Errorf("page renders essentially blank — only %.2f%% of pixels differ from the background",
					ink*100)
			}
		})
	}
}

// TestListDetailSharesOneSlot pins the property that makes the template worth
// having: one collection drives both halves, so the binder can scope the detail
// pane by the table's selection and the user is asked for the data once.
func TestListDetailSharesOneSlot(t *testing.T) {
	tmpl, ok := Get("list-detail")
	if !ok {
		t.Fatal("list-detail not registered")
	}
	if len(tmpl.Slots) != 1 {
		t.Fatalf("want 1 slot, got %d", len(tmpl.Slots))
	}
	inst, _, err := Instantiate(catalog.New(), tmpl, "orders_page")
	if err != nil {
		t.Fatalf("instantiate: %v", err)
	}
	if len(inst.Slots) != 1 {
		t.Fatalf("want 1 bound slot, got %d", len(inst.Slots))
	}
	var rows, record bool
	for _, tgt := range inst.Slots[0].Targets {
		switch tgt.Scope {
		case pagegen.BindRows:
			rows = true
		case pagegen.BindRecord:
			record = true
		}
	}
	if !rows || !record {
		t.Errorf("want the slot to feed both a rows and a record target, got rows=%v record=%v", rows, record)
	}
}

// TestInstantiateNamesThePage checks the identity gowrite and goread agree on
// comes from the caller's file name, not the template's own name.
func TestInstantiateNamesThePage(t *testing.T) {
	tmpl, _ := Get("record-form")
	inst, _, err := Instantiate(catalog.New(), tmpl, "customer_edit")
	if err != nil {
		t.Fatalf("instantiate: %v", err)
	}
	if got, want := inst.Page.FileName, "customer_edit.glimmer.go"; got != want {
		t.Errorf("FileName = %q, want %q", got, want)
	}
	if got, want := inst.Page.TypeName, "CustomerEdit"; got != want {
		t.Errorf("TypeName = %q, want %q", got, want)
	}
}

// TestInstantiateDoesNotMutateTemplate guards the deep copy: registered
// templates are shared, and substitution must not write slot references out of
// the original.
func TestInstantiateDoesNotMutateTemplate(t *testing.T) {
	tmpl, _ := Get("list-detail")
	if _, _, err := Instantiate(catalog.New(), tmpl, "first"); err != nil {
		t.Fatalf("instantiate: %v", err)
	}
	again, _ := Get("list-detail")
	var refs int
	walkBlocks(again.Layout.Root, func(b pagegen.Block) {
		if _, ok := slotName(b.Entity); ok {
			refs++
		}
	})
	if refs == 0 {
		t.Error("template layout no longer references any slot; instantiation wrote through the shared value")
	}
}

func TestValidateRejects(t *testing.T) {
	base := func() Template {
		tmpl, _ := Get("record-form")
		return tmpl
	}
	cases := []struct {
		name string
		want string
		mut  func(*Template)
	}{
		{"dangling slot reference", "undeclared slot", func(tm *Template) {
			tm.Layout.Root.Children[0].Entity = SlotRef("nope")
		}},
		{"slot nothing reads", "no block reads it", func(tm *Template) {
			tm.Slots = append(tm.Slots, Slot{
				Name: "extra", Kind: SlotRows,
				Placeholder: sampleItems("Extra", "unused"),
			})
		}},
		{"placeholder without fields", "no fields", func(tm *Template) {
			tm.Slots[0].Placeholder.Fields = nil
		}},
		{"no description", "no Desc", func(tm *Template) { tm.Desc = "" }},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tmpl := base()
			// Copy the layout so a mutation cannot leak into the registry.
			tmpl.Layout.Root = substitute(tmpl.Layout.Root, nil)
			tmpl.Slots = append([]Slot(nil), tmpl.Slots...)
			tc.mut(&tmpl)
			err := tmpl.Validate()
			if err == nil {
				t.Fatalf("want an error mentioning %q, got nil", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Errorf("error %q does not mention %q", err, tc.want)
			}
		})
	}
}

func TestBindingSummary(t *testing.T) {
	cases := map[string]string{
		"list-detail": "One collection",
		"record-form": "One record",
		"dashboard":   "One collection",
	}
	for id, want := range cases {
		tmpl, ok := Get(id)
		if !ok {
			t.Fatalf("%s not registered", id)
		}
		if got := tmpl.BindingSummary(); got != want {
			t.Errorf("%s: BindingSummary = %q, want %q", id, got, want)
		}
	}
}

func TestSearchTextCoversNameAndTags(t *testing.T) {
	tmpl, _ := Get("list-detail")
	text := tmpl.SearchText()
	for _, want := range []string{tmpl.Name, tmpl.Desc, "master-detail"} {
		if !strings.Contains(text, want) {
			t.Errorf("SearchText missing %q: %s", want, text)
		}
	}
}

// TestDashboardStatCardRoles pins the Dashboard template's summary band: every
// stat card resolves to a filled card holding an Overline caption over a
// Display figure (the big-dashboard-number role), the pair the page
// generator's stat strip uses.
func TestDashboardStatCardRoles(t *testing.T) {
	tmpl, ok := Get("dashboard")
	if !ok {
		t.Fatal("dashboard not registered")
	}
	inst, gaps, err := Instantiate(catalog.New(), tmpl, "overview")
	if err != nil {
		t.Fatalf("instantiate: %v", err)
	}
	for _, g := range gaps {
		t.Errorf("unresolved gap: %s", g)
	}
	want := map[string]string{
		"Total": "UITextStyleOverline", "128": "UITextStyleDisplaySmall",
		"Active": "UITextStyleOverline", "34": "UITextStyleDisplaySmall",
		"Done": "UITextStyleOverline", "94": "UITextStyleDisplaySmall",
	}
	// A card is a node whose children are exactly the caption and figure
	// labels: the caption first, the figure under it.
	var cards int
	var visit func(n models.NodeJSON)
	visit = func(n models.NodeJSON) {
		if len(n.Children) == 2 && n.Children[0].Type == "Label" && n.Children[1].Type == "Label" {
			caption, _ := n.Children[0].Props["Text"].(string)
			figure, _ := n.Children[1].Props["Text"].(string)
			if want[caption] == "UITextStyleOverline" && want[figure] == "UITextStyleDisplaySmall" {
				cards++
				if got := n.Children[0].Props["Typography"]; got != "UITextStyleOverline" {
					t.Errorf("stat card %q caption Typography = %v, want UITextStyleOverline", caption, got)
				}
				if got := n.Children[1].Props["Typography"]; got != "UITextStyleDisplaySmall" {
					t.Errorf("stat card %q figure %q Typography = %v, want UITextStyleDisplaySmall", caption, figure, got)
				}
			}
		}
		for _, c := range n.Children {
			visit(c)
		}
	}
	visit(inst.Page.Document.Root)
	if cards != 3 {
		t.Errorf("found %d stat cards in the resolved dashboard, want 3 (Total, Active, Done)", cards)
	}
}

package variantio

import (
	"slices"
	"strings"
	"testing"

	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
	"github.com/ricochet2200/glimmer/theme"
)

// A project's folder is not a widget package because it is called like one.
func TestFilterForPackageTellsPackagesByPath(t *testing.T) {
	RegisterOwnerPackage("FontCard", "example.com/garnish/cards")
	defer UnregisterOwnerPackage("FontCard")
	in := []catalog.Variant{{Base: "Timeline", Name: "CompactDots"}, {Base: "FontCard", Name: "Button"}}
	for _, name := range []string{"inputs", "cards", "pages"} {
		for _, path := range []string{"", "example.com/lab/" + name} {
			if got := FilterForPackage(Package{name, path}, in); len(got) != 2 {
				t.Errorf("%s (%q) keeps %+v", name, path, got)
			}
		}
	}
	// The enum is not that package's own, then.
	timeline := []catalog.Variant{{Base: "Timeline", Name: "Mine", FieldOverrides: []catalog.FieldOverride{{Field: "Variant", Value: inputs.TimelineCompact}}}}
	if src := string(Emit(Package{Name: "inputs"}, timeline)); !strings.Contains(src, "inputs.TimelineCompact") || !strings.Contains(src, `"github.com/ricochet2200/glimmer/inputs"`) {
		t.Errorf("a project's inputs:\n%s", src)
	}
}

// strange has what no save of this version writes: other forms, a variant that cannot be
// loaded, a statement, a setting and a comment that it does not know.
const strange = `// Ours.

package pages

import (
	"example.com/lab/looks"
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/theme"
)

func init() {
	// by hand
	catalog.RegisterVariant(catalog.Variant{Name: "B", Base: "Label",
		Summary: "b"}) // the second
	catalog.RegisterVariant(catalog.Variant{Base: "Label", Name: "D", FieldOverrides: []catalog.FieldOverride{{Field: "Fill", Value: theme.ColorValue{Token: theme.ColorToken("Primary")}}}})
	catalog.RegisterVariant(catalog.Variant{Base: "Label", Name: "New", Glow: 3})
	catalog.RegisterVariant(catalog.Variant{Base: "NoSuchWidget", Name: "X"})
	looks.Register()
}
`

func TestUpdate(t *testing.T) {
	pkg := Package{Name: "pages"}
	v := func(name, summary string) catalog.Variant {
		return catalog.Variant{Base: "Label", Name: name, Summary: summary}
	}
	all, err := Parse(FileName, []byte(strange))
	if err != nil || len(all) != 4 {
		t.Fatalf("%+v, %v", all, err)
	}
	was := all[:3] // X could not be registered
	d := was[1]
	b := "\tcatalog.RegisterVariant(catalog.Variant{Name: \"B\", Base: \"Label\",\n\t\tSummary: \"b\"}) // the second\n"
	line := func(v catalog.Variant) string { return "\tcatalog.RegisterVariant(" + emitVariant(v, pkg) + ")\n" }
	dLine := line(d)
	themeImport := "\t\"github.com/ricochet2200/glimmer/theme\"\n"
	owned := v("B", "b")
	owned.Owner = "project:/somewhere"

	for name, c := range map[string]struct {
		now     []catalog.Variant
		replace []string // in strange
		err     string
	}{
		"nothing":        {now: was},
		"another owner":  {now: []catalog.Variant{owned, d, was[2]}},
		"one more":       {now: append(slices.Clone(was), v("C", "c")), replace: []string{dLine, line(v("C", "c")) + dLine}},
		"one at the end": {now: append(slices.Clone(was), v("Z", "z")), replace: []string{"\tcatalog.RegisterVariant(catalog.Variant{Base: \"NoSuch", line(v("Z", "z")) + "\tcatalog.RegisterVariant(catalog.Variant{Base: \"NoSuch"}},
		"changed":        {now: []catalog.Variant{v("B", "other"), d, was[2]}, replace: []string{b, line(v("B", "other"))}},
		"deleted":        {now: []catalog.Variant{was[0], was[2]}, replace: []string{dLine, "", themeImport, ""}},
		"all deleted":    {now: nil, replace: []string{b, "", dLine, "", "\tcatalog.RegisterVariant(catalog.Variant{Base: \"Label\", Name: \"New\", Glow: 3})\n", "", themeImport, ""}},
		"unknown inside": {now: []catalog.Variant{was[0], d, v("New", "changed")}, err: "does not know"},
		"taken name":     {now: append(slices.Clone(was), catalog.Variant{Base: "NoSuchWidget", Name: "X", Summary: "mine"}), err: "another variant NoSuchWidget/X"},
	} {
		t.Run(name, func(t *testing.T) {
			got, err := Update(pkg, []byte(strange), was, c.now)
			if c.err != "" {
				if err == nil || !strings.Contains(err.Error(), c.err) {
					t.Errorf("error %v, want one with %q", err, c.err)
				}
				return
			}
			if want := strings.NewReplacer(c.replace...).Replace(strange); err != nil || string(got) != want {
				t.Errorf("error %v, got\n%s\nwant\n%s", err, got, want)
			}
		})
	}

	// A file that does not parse changes only when nobody wants to change it.
	broken := []byte("package pages\n\nfunc init() {\n")
	if got, err := Update(pkg, broken, nil, nil); err != nil || string(got) != string(broken) {
		t.Errorf("a file that does not parse is %q, %v", got, err)
	}
	if _, err := Update(pkg, broken, nil, was); err == nil {
		t.Error("a file that does not parse was changed")
	}

	// What goes in one by one is what a file of all has, and the last one takes it along.
	var src []byte
	var in []catalog.Variant
	fill := v("A", "a")
	fill.ChildRules = []catalog.CondRule{{Op: "equals", Value: "x", Fill: theme.ColorValue{Token: theme.ColorPrimary}}}
	for _, add := range []catalog.Variant{d, v("Z", "z"), fill, {Base: "Button", Name: "Q"}} {
		if src, err = Update(pkg, src, in, append(slices.Clone(in), add)); err != nil {
			t.Fatal(err)
		}
		in = append(in, add)
	}
	if want := Emit(pkg, in); string(src) != string(want) || !strings.Contains(string(want), "glimmer/theme") {
		t.Errorf("got\n%s\nwant\n%s", src, want)
	}
	if got, err := Update(pkg, src, in, nil); got != nil || err != nil {
		t.Errorf("without variants the file is\n%s, %v", got, err)
	}
}

package pagegen

import (
	"strings"
	"testing"
	"unicode/utf8"

	"example.com/garnish/app/catalog"
	glimcat "github.com/ricochet2200/glimmer/catalog"
)

// Prop values are the one part of a PageSpec that is arbitrary text a model
// wrote, and they end up inside Go string literals in a file that then has to
// parse. A value containing a quote, a backtick, a newline or a lone backslash
// is the classic way an emitter produces source that will not compile — and
// because goread's parse is best-effort, a value that survives quoting but not
// reading comes back as a silently shorter string instead of an error.
//
// The emit gate proves both halves at once, so the only thing these tests have
// to do is push hostile text through it.

// nastyStrings are the values that break naive quoting.
var nastyStrings = []string{
	``,
	` `,
	`"`,
	`""`,
	"`",
	"a`b",
	`\`,
	`\\`,
	`\n`,
	"real\nnewline",
	"carriage\rreturn",
	"tab\there",
	"nul\x00byte",
	`%s %d %v %%`,
	`{{.Template}}`,
	`</script>`,
	`'; DROP TABLE pages; --`,
	"unicode — ‘quoted’ … 🙂",
	"combining é",
	"rtl ‮override",
	strings.Repeat("long ", 400),
	`github.com/ricochet2200/glimmer/inputs`,
	`inputs.NewButton("x", "y")`,
	`theme.Active().Tokens.Space(2)`,
}

// TestNastyStringPropsSurviveEmitPage runs the hostile corpus through the
// widgets that actually carry user text. It is deterministic, so it runs on
// every `go test` rather than only when someone remembers to fuzz.
func TestNastyStringPropsSurviveEmitPage(t *testing.T) {
	targets := []struct{ widget, field string }{
		{"Button", "Text"},
		{"Label", "Text"},
		{"TextInput", "Label"},
		{"Chip", "Label"},
		{"Alert", "Message"},
	}
	for _, target := range targets {
		target := target
		t.Run(target.widget+"."+target.field, func(t *testing.T) {
			for _, value := range nastyStrings {
				reg := catalog.New()
				page, _ := NewResolver(reg, nil).ResolvePage(PageLayout{
					Name: "Nasty",
					Root: Block{Primitive: "Page", Children: []Block{
						{Primitive: target.widget, Props: map[string]any{target.field: value}},
					}},
				})
				src, _, err := EmitPage(reg, page, "pages")
				if err != nil {
					t.Errorf("%s.%s = %q does not survive the emit gate: %v\n%s",
						target.widget, target.field, value, err, src)
				}
			}
		})
	}
}

// FuzzEmitPageSurvivesArbitraryProps widens the same probe over the whole
// palette and over prop NAMES as well as values. A name that matches no field
// is a Gap by contract, never an error — pagegen promises a spec that is merely
// under-specified still produces a page that parses and renders.
func FuzzEmitPageSurvivesArbitraryProps(f *testing.F) {
	for i, value := range nastyStrings {
		f.Add(i, "Text", value)
		f.Add(i, "Label", value)
		f.Add(i, value, "Sample") // the value as the prop NAME
	}
	f.Add(0, "", "")
	f.Add(-1, "Variant", "NoSuchVariant")

	f.Fuzz(func(t *testing.T, which int, key, value string) {
		if !utf8.ValidString(key) || !utf8.ValidString(value) {
			t.Skip()
		}
		all := glimcat.All()
		if len(all) == 0 {
			t.Skip()
		}
		entry := all[((which%len(all))+len(all))%len(all)]

		reg := catalog.New()
		page, _ := NewResolver(reg, nil).ResolvePage(PageLayout{
			Name: "Fuzz",
			Root: Block{Primitive: "Page", Children: []Block{
				{Primitive: entry.Name, Props: map[string]any{key: value}},
			}},
		})
		src, gaps, err := EmitPage(reg, page, "pages")
		if err != nil {
			t.Fatalf("%s with prop %q=%q does not survive the emit gate: %v\n%s",
				entry.Name, key, value, err, src)
		}
		// A gap is the sanctioned way to report an unusable hint. It must still
		// be readable — a gap whose Context is empty tells the next rung of the
		// ladder nothing, which is the whole reason gaps exist.
		for _, g := range gaps {
			if g.Kind == "" || strings.TrimSpace(g.Where) == "" {
				t.Fatalf("%s with prop %q=%q produced an unaddressed gap: %+v", entry.Name, key, value, g)
			}
		}
	})
}

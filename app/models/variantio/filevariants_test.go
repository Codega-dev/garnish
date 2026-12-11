package variantio

import (
	"testing"
)

// File-level variant blocks (.glimmer.go style: top-level vars plus init()
// registrations) must extract without executing the file — this is how served
// plugin view bytes and project files load their variants.
func TestFileVariants(t *testing.T) {
	src := `package views

import (
	"github.com/ricochet2200/glimmer/catalog"
	"github.com/ricochet2200/glimmer/inputs"
)

// TreeStrata is a file-level variant block: a plugin-owned look for a
// foreign base, stored with its file rather than in a project bucket.
var TreeStrata = catalog.Variant{
	Base:  "Tree",
	Name:  "Strata",
	Owner: "mci",
	FieldOverrides: []catalog.FieldOverride{
		{Field: "CellGap", Value: 1},
	},
	InspectorFields: []string{"CellGap"},
}

func init() {
	catalog.RegisterOwnedVariant("mci", catalog.Variant{
		Base: "Tree",
		Name: "Compact",
		FieldOverrides: []catalog.FieldOverride{
			{Field: "RowPadV", Value: 1},
		},
	})
	catalog.RegisterVariant(catalog.Variant{
		Base: "Tree",
		Name: "Legacy",
	})
}
`
	got, err := FileVariants("tree_strata_variant.glimmer.go", []byte(src))
	if err != nil {
		t.Fatalf("FileVariants: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("FileVariants = %+v, want 3 blocks", got)
	}
	if got[0].Name != "Strata" || got[0].Owner != "mci" {
		t.Errorf("var block = %+v, want Strata/mci", got[0])
	}
	if len(got[0].FieldOverrides) != 1 || got[0].FieldOverrides[0].Field != "CellGap" {
		t.Errorf("var block overrides = %+v, want [CellGap]", got[0].FieldOverrides)
	}
	if got[1].Name != "Compact" || got[1].Owner != "mci" {
		t.Errorf("owned call = %+v, want Compact/mci", got[1])
	}
	if got[2].Name != "Legacy" || got[2].Owner != "" {
		t.Errorf("legacy call = %+v, want Legacy/unowned", got[2])
	}
}

// A file with no variant blocks yields none, not an error.
func TestFileVariantsEmpty(t *testing.T) {
	src := "package views\n\nfunc (p *Panel) Build() {}\n"
	got, err := FileVariants("status.glimmer.go", []byte(src))
	if err != nil {
		t.Fatalf("FileVariants: %v", err)
	}
	if len(got) != 0 {
		t.Fatalf("FileVariants = %+v, want none", got)
	}
}

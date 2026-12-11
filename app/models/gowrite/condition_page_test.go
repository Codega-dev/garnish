package gowrite_test

import (
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/ops"
	"github.com/ricochet2200/glimmer/predicate"
)

// conditionDoc is a page holding one Condition with constructor args, a
// selected variant, a stored value and a field-list dataset bound to it. It
// returns the value and the field list the page must reload with.
func conditionDoc() (*models.Document, string, *models.SchemaSpec) {
	value := predicate.Node{Op: predicate.OpEq, Ref: "status", Val: "open"}.Canonical()
	spec := &models.SchemaSpec{Fields: []models.SchemaField{
		{Field: "status", Label: "Status", Kind: models.SchemaKindChoice, Options: []string{"open", "closed"}},
		{Field: "points", Label: "Points", Kind: models.SchemaKindNumber},
	}}

	doc := models.New()
	doc.AddChild("root", models.NodeJSON{
		Type: "Condition", ID: "cond",
		Props: map[string]interface{}{"Value": value, "VariantName": "Filled Small"},
	})
	doc.Datasets = append(doc.Datasets, models.Dataset{
		Name: "condFields", Target: "cond",
		Op:     ops.TableQuery{Field: "bugs"},
		Schema: spec,
	})
	return doc, value, spec
}

// TestConditionPage_SavesCompilesAndReloads drives a page holding a Condition
// through the real save path: the constructor's extra args, the selected
// variant, the stored value, and a field-list dataset bound to it. The page
// must compile (the schema literal needs the predicate import, the ctor needs
// its args) and reload with nothing lost. Parsing alone would miss a missing
// import; only a compiler sees it.
func TestConditionPage_SavesCompilesAndReloads(t *testing.T) {
	reg := catalog.New()
	doc, value, spec := conditionDoc()

	dir := filepath.Join(t.TempDir(), "condpage")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "filters.glimmer.go")
	// The designer's save is Save then CleanImports (pages.saveDoc): gowrite
	// writes the data-section imports coarsely and goimports trims the rest.
	if err := gowrite.Save(path, doc, reg); err != nil {
		t.Fatalf("gowrite.Save: %v", err)
	}
	if err := gowrite.CleanImports(path); err != nil {
		t.Fatalf("gowrite.CleanImports: %v", err)
	}
	sources, _ := filepath.Glob(filepath.Join(dir, "*.go"))
	var all strings.Builder
	for _, s := range sources {
		body, _ := os.ReadFile(s)
		all.Write(body)
	}
	src := all.String()
	for _, want := range []string{
		`inputs.NewCondition("cond", nil, predicate.Node{})`,
		`catalog.ApplyVariant(cond, "Condition", "Filled Small")`,
		`cond.SetSchema(predicate.SliceSchema{`,
	} {
		if !strings.Contains(src, want) {
			t.Errorf("saved page is missing %q\n%s", want, src)
		}
	}

	back, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	node := back.FindByID("cond")
	if node == nil {
		t.Fatal("the condition did not survive the reload")
	}
	if node.Props["Value"] != value {
		t.Errorf("Value after reload = %v, want %s", node.Props["Value"], value)
	}
	if node.Props["VariantName"] != "Filled Small" {
		t.Errorf("VariantName after reload = %v", node.Props["VariantName"])
	}
	var got *models.SchemaSpec
	for _, ds := range back.Datasets {
		if ds.Target == "cond" {
			got = ds.Schema
		}
	}
	if !reflect.DeepEqual(got, spec) {
		t.Errorf("field list after reload = %#v, want %#v", got, spec)
	}

	if testing.Short() {
		t.Skip("building the saved page is full-tier only; under -short " +
			"TestEmitFile_ImportsCompileWithoutGoimports/saved_condition_page compiles the same page")
	}
	cmd := exec.Command("go", append([]string{"build", "-o", os.DevNull}, sources...)...)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("saved page does not compile:\n%s\n--- source ---\n%s", out, src)
	}
}

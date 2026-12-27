package pages

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models/variantio"
	glimcat "github.com/ricochet2200/glimmer/catalog"
)

const (
	theirVariant = `	catalog.RegisterVariant(catalog.Variant{Base: "Label", Name: "Theirs", Summary: "by hand",
		InspectorFields: []string{"Text"}})
`
	// What saves of older versions left: the folder on somebody's computer, and the app's own
	// variants, without what a file cannot hold.
	oldVariants = `	catalog.RegisterVariant(catalog.Variant{Base: "FontCard", Name: "Button", Owner: "project:/home/ann/lab", Summary: "FontCard Button archetype."})
	catalog.RegisterVariant(catalog.Variant{Base: "Label", Name: "Anns", Owner: "project:/home/ann/lab", Summary: "ann"})
`
)

// variantsFolder makes a folder with the page a.glimmer.go and a variants file with init.
func variantsFolder(t *testing.T, root, name, init string) (page string, file func() string) {
	t.Helper()
	dir := filepath.Join(root, name)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	page = filepath.Join(dir, "a.glimmer.go")
	path := filepath.Join(dir, variantio.FileName)
	src := "package " + name + "\n\nimport \"github.com/ricochet2200/glimmer/catalog\"\n\nfunc init() {\n" + init + "}\n"
	for p, s := range map[string]string{page: shellGlimmerTemplate("Rail"), path: src} {
		if err := os.WriteFile(p, []byte(s), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return page, func() string {
		b, err := os.ReadFile(path)
		if err != nil {
			return ""
		}
		return string(b)
	}
}

// keepVariants puts the process's variants back after the test.
func keepVariants(t *testing.T) {
	before, dir := catalog.CustomVariants(), loadedVariantsDir
	t.Cleanup(func() {
		for _, v := range catalog.CustomVariants() {
			glimcat.UnregisterVariant(v.Base, v.Name)
		}
		for _, v := range before {
			catalog.RegisterVariant(v)
		}
		loadedVariantsDir = dir
	})
}

func openAndSave(t *testing.T, page string, between func()) {
	t.Helper()
	doc, err := openDoc(page, catalog.New())
	if err != nil {
		t.Fatal(err)
	}
	between()
	if err := saveDoc(page, doc, catalog.New()); err != nil {
		t.Fatal(err)
	}
}

func has(t *testing.T, file string, want string, not ...string) {
	t.Helper()
	if !strings.Contains(file, want) {
		t.Errorf("no %q in\n%s", want, file)
	}
	for _, s := range not {
		if strings.Contains(file, s) {
			t.Errorf("%q is in\n%s", s, file)
		}
	}
}

func TestSaveDoc_Variants(t *testing.T) {
	for _, c := range []struct{ name, folder, mod string }{
		{"pages", "pages", "module example.com/lab\n"},
		{"another folder", "screens", "module example.com/lab\n"},
		{"no module", "pages", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			keepVariants(t)
			root := t.TempDir()
			if c.mod != "" {
				if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte(c.mod), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			page, file := variantsFolder(t, root, c.folder, theirVariant)
			before := file()
			openAndSave(t, page, func() {})
			if file() != before {
				t.Fatalf("an unchanged save made it\n%s", file())
			}

			openAndSave(t, page, func() {
				catalog.RegisterVariant(catalog.Variant{Base: "Label", Name: "Mine", Summary: "session"})
			})
			has(t, file(), theirVariant, "CompactDots", "FontCard", "ChatTabsPanel", "Owner", root)
			has(t, file(), `Name: "Mine", Summary: "session"`)

			openAndSave(t, page, func() {
				catalog.RegisterVariant(catalog.Variant{Base: "Label", Name: "Mine", Summary: "changed", Owner: projectOwner(filepath.Dir(page))})
				glimcat.UnregisterVariant("Label", "Theirs")
			})
			has(t, file(), `Name: "Mine", Summary: "changed"`, "Theirs")

			openAndSave(t, page, func() { glimcat.UnregisterVariant("Label", "Mine") })
			if s := file(); s != "" {
				t.Errorf("without variants there is still\n%s", s)
			}
		})
	}
}

// What the app could not load is not the person's to lose.
func TestSaveDoc_VariantsNotUnderstood(t *testing.T) {
	keepVariants(t)
	const unknown = `	catalog.RegisterVariant(catalog.Variant{Base: "NoSuchWidget", Name: "X"})
`
	page, file := variantsFolder(t, t.TempDir(), "pages", unknown)
	before := file()
	openAndSave(t, page, func() {})
	if file() != before {
		t.Fatalf("an unchanged save made it %q", file())
	}
	openAndSave(t, page, func() { catalog.RegisterVariant(catalog.Variant{Base: "Label", Name: "Mine"}) })
	has(t, file(), unknown)
	openAndSave(t, page, func() { glimcat.UnregisterVariant("Label", "Mine") })
	if file() != before {
		t.Errorf("it is\n%s", file())
	}

	broken := "package pages\n\nfunc init() {\n"
	if err := os.WriteFile(filepath.Join(filepath.Dir(page), variantio.FileName), []byte(broken), 0o644); err != nil {
		t.Fatal(err)
	}
	openAndSave(t, page, func() {})
	if file() != broken {
		t.Errorf("a file that does not parse is\n%s", file())
	}
}

func TestSaveDoc_VariantsOfOlderVersions(t *testing.T) {
	keepVariants(t)
	page, file := variantsFolder(t, t.TempDir(), "screens", oldVariants)
	other, _ := variantsFolder(t, t.TempDir(), "screens", "")
	before := file()
	openAndSave(t, page, func() {
		if v, _ := glimcat.LookupVariant("FontCard", "Button"); len(v.FieldOverrides) == 0 {
			t.Error("the copy took the place of the app's own")
		}
	})
	if file() != before {
		t.Errorf("an unchanged save made it\n%s", file())
	}
	openAndSave(t, page, func() { glimcat.UnregisterVariant("Label", "Anns") })
	has(t, file(), "FontCard", "Anns")

	// One of the app's own that the person changed is theirs, in this project only.
	own, _ := glimcat.LookupVariant("Timeline", "CompactDots")
	openAndSave(t, page, func() {
		v := own
		v.Summary = "changed"
		catalog.RegisterVariant(v)
	})
	has(t, file(), `Name: "CompactDots", Summary: "changed"`)
	openAndSave(t, other, func() {
		if v, ok := glimcat.LookupVariant("Timeline", "CompactDots"); !ok || v.Summary != own.Summary {
			t.Errorf("another project has %+v", v)
		}
		if _, ok := glimcat.LookupVariant("FontCard", "Button"); !ok {
			t.Error("the app's own went with the project's copy")
		}
	})
}

// The catalog has the variants of one folder. A save in another one still has its own.
func TestSaveDoc_VariantsOfTwoFolders(t *testing.T) {
	keepVariants(t)
	root := t.TempDir()
	a, fileA := variantsFolder(t, root, "pages", theirVariant)
	b, fileB := variantsFolder(t, root, "screens", "\tcatalog.RegisterVariant(catalog.Variant{Base: \"Label\", Name: \"B\"})\n")
	beforeA, beforeB := fileA(), fileB()
	doc, err := openDoc(a, catalog.New())
	if err != nil {
		t.Fatal(err)
	}
	openAndSave(t, b, func() {})
	if err := saveDoc(a, doc, catalog.New()); err != nil {
		t.Fatal(err)
	}
	if fileA() != beforeA || fileB() != beforeB {
		t.Fatalf("they are\n%s\n%s", fileA(), fileB())
	}

	// An edit is not lost because another folder's page was opened before the save.
	if doc, err = openDoc(a, catalog.New()); err != nil {
		t.Fatal(err)
	}
	catalog.RegisterVariant(catalog.Variant{Base: "Label", Name: "Theirs", Summary: "edited", Owner: projectOwner(filepath.Dir(a))})
	openAndSave(t, b, func() {})
	if err := saveDoc(a, doc, catalog.New()); err != nil {
		t.Fatal(err)
	}
	has(t, fileA(), `Summary: "edited"`, `Name: "B"`)
	for _, v := range variantsOf(filepath.Dir(a)) {
		if v.Owner != projectOwner(filepath.Dir(a)) {
			t.Errorf("%s belongs to %q", v.Name, v.Owner)
		}
	}
	if fileB() != beforeB {
		t.Errorf("the other has\n%s", fileB())
	}
}

// garnish's own widget packages are told by their path, so their widgets must say it: a save
// there claims no other package's variant, and a project's folder of the same name is not one.
func TestVariantsOfGarnishPackages(t *testing.T) {
	for _, w := range glimcat.All() {
		if (w.Qualifier == "pages" || w.Qualifier == "cards") && w.ImportPath != "example.com/garnish/"+w.Qualifier {
			t.Errorf("%s.%s says that it is in %q", w.Qualifier, w.Name, w.ImportPath)
		}
	}
	in := []catalog.Variant{{Base: "Label", Name: "Mine"}, {Base: "FontCard", Name: "Mine"}}
	for path, want := range map[string]int{"example.com/garnish/cards": 1, "example.com/garnish/pages": 0, "example.com/lab/cards": 2, "example.com/lab/pages": 2} {
		if got := variantio.FilterForPackage(variantio.Package{Name: filepath.Base(path), ImportPath: path}, in); len(got) != want {
			t.Errorf("%s may have %+v", path, got)
		}
	}
}

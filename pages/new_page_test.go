package pages

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/pagegen"
	"example.com/garnish/app/pagetemplates"
)

// The new-page name is free text from a dialog field, and createPage turns it
// into a filesystem path. Everything here is something a person could type.

// TestPageNameCannotEscapeTheDirectory is the one that would matter most: a
// name is joined onto the chosen directory, so anything path-like in it writes
// somewhere the user did not choose.
func TestPageNameCannotEscapeTheDirectory(t *testing.T) {
	escapes := []string{
		"../evil", "../../evil", "..\\evil", "/etc/evil", `C:\Windows\evil`,
		"sub/dir/page", "sub\\dir\\page", "..", ".", "./page", "~/page",
	}
	for _, name := range escapes {
		t.Run(name, func(t *testing.T) {
			stem := pagegen.PageStem(strings.TrimSpace(name))
			if stem == "" {
				return // refused outright, which is also fine
			}
			if strings.ContainsAny(stem, `/\`) {
				t.Fatalf("stem %q from name %q still contains a path separator", stem, name)
			}
			if stem == ".." || strings.HasPrefix(stem, ".") {
				t.Fatalf("stem %q from name %q is a relative path element", stem, name)
			}
			// The joined path has to stay inside the directory.
			dir := t.TempDir()
			got := filepath.Join(dir, stem+".glimmer.go")
			rel, err := filepath.Rel(dir, got)
			if err != nil || strings.HasPrefix(rel, "..") {
				t.Fatalf("name %q produced %q, which is outside %q", name, got, dir)
			}
		})
	}
}

// The file the page is written to and the receiver type inside it must agree —
// goread finds Build() by deriving the receiver from the file name. A caller
// that derives its own path from raw text breaks that agreement silently.
func TestWrittenFileNameAgreesWithTheDocument(t *testing.T) {
	names := []string{
		"type", "func", "range", "select", "layout", "theme", "123", "123abc",
		"My Page", "my-page", "é", "..", "order date", "page",
	}
	for _, name := range names {
		t.Run(name, func(t *testing.T) {
			stem := pagegen.PageStem(name)
			if stem == "" {
				t.Fatalf("name %q normalised to nothing", name)
			}
			// This is what createPage writes it as.
			fileName := stem + ".glimmer.go"

			// And this is what the document instantiated under the same stem
			// believes its own file is called.
			tmpl, ok := pagetemplates.Get("data-table")
			if !ok {
				t.Skip("data-table not registered")
			}
			inst, _, err := pagetemplates.Instantiate(catalog.New(), tmpl, stem)
			if err != nil {
				t.Fatalf("instantiate: %v", err)
			}
			if inst.Page.FileName != fileName {
				t.Errorf("name %q: file written as %q but the document says %q",
					name, fileName, inst.Page.FileName)
			}
			if got := models.DeriveReceiverTypeName(fileName); got != inst.Page.TypeName {
				t.Errorf("name %q: file %q derives receiver %q, document has %q",
					name, fileName, got, inst.Page.TypeName)
			}
		})
	}
}

// PageStem has to be idempotent, because it is applied once where the file name
// is chosen and again inside the resolver. A second pass that changed the answer
// would put the document and the file back out of step.
func TestPageStemIsIdempotent(t *testing.T) {
	for _, name := range []string{
		"type", "func", "layout", "123", "é", "..", "My Page", "a/b", "page",
		"type_page", "orders", "", "   ", "select", "chan",
	} {
		once := pagegen.PageStem(name)
		if twice := pagegen.PageStem(once); twice != once {
			t.Errorf("PageStem(%q) = %q, but PageStem(%q) = %q", name, once, once, twice)
		}
	}
}

// A name that normalises to nothing must not produce a dotfile.
func TestPageStemNeverProducesAHiddenFile(t *testing.T) {
	for _, name := range []string{"", "   ", "é", "🙂", "...", "---", "!!!", "\x00"} {
		stem := pagegen.PageStem(name)
		if strings.HasPrefix(stem, ".") || stem == "" {
			t.Errorf("name %q produced stem %q", name, stem)
		}
	}
}

// Two names that a person would consider different must not land on one file,
// or creating the second reports "already exists" for no visible reason.
func TestDistinctPageNamesDoNotCollide(t *testing.T) {
	seen := map[string]string{}
	for _, name := range []string{
		"Invoices", "Customers", "Order Date", "Order Total", "Settings", "Reports",
	} {
		stem := pagegen.PageStem(name)
		if prior, dup := seen[stem]; dup {
			t.Errorf("%q and %q both normalise to %q", prior, name, stem)
		}
		seen[stem] = name
	}
}

// createPage refuses to overwrite. Losing a page someone already wrote is the
// worst thing this flow could do.
func TestCreatePageRefusesToOverwrite(t *testing.T) {
	dir := t.TempDir()
	existing := filepath.Join(dir, "taken.glimmer.go")
	if err := os.WriteFile(existing, []byte("package pages\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(existing)
	if err != nil {
		t.Fatal(err)
	}

	d := &Designer{}
	_, _, err = d.createPage(dir, NewPageChoice{Name: "taken", Kind: NewPageBlank})
	if err == nil {
		t.Fatal("createPage overwrote an existing file")
	}
	if !strings.Contains(err.Error(), "already exists") {
		t.Errorf("unhelpful error for a name collision: %v", err)
	}
	after, err := os.ReadFile(existing)
	if err != nil {
		t.Fatal(err)
	}
	if string(after) != string(before) {
		t.Error("the existing file was modified")
	}
}

// The overwrite guard has to survive normalisation: a name that normalises onto
// an existing file must still be refused.
func TestOverwriteGuardAppliesAfterNormalisation(t *testing.T) {
	dir := t.TempDir()
	// "My Page" normalises to "my_page".
	if err := os.WriteFile(filepath.Join(dir, "my_page.glimmer.go"), []byte("package pages\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	d := &Designer{}
	if _, _, err := d.createPage(dir, NewPageChoice{Name: "My Page", Kind: NewPageBlank}); err == nil {
		t.Error("a name that normalises onto an existing file was allowed to overwrite it")
	}
}

// An empty or unusable name must be refused with something a person can act on,
// not written as a mystery file.
func TestCreatePageRefusesUnusableNames(t *testing.T) {
	d := &Designer{}
	for _, name := range []string{"", "   ", ".glimmer.go", "\t"} {
		if _, _, err := d.createPage(t.TempDir(), NewPageChoice{Name: name, Kind: NewPageBlank}); err == nil {
			t.Errorf("name %q was accepted", name)
		}
	}
}

// suggestPageStem must actually avoid a collision, or the dialog pre-fills a
// name that immediately fails.
func TestSuggestPageStemAvoidsExistingFiles(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 5; i++ {
		stem := suggestPageStem(dir)
		path := filepath.Join(dir, stem+docExt)
		if _, err := os.Stat(path); err == nil {
			t.Fatalf("suggested %q, which already exists", stem)
		}
		if got := pagegen.PageStem(stem); got != stem {
			t.Errorf("suggested %q, which normalises to %q — the dialog would create a "+
				"differently named file than it proposed", stem, got)
		}
		if err := os.WriteFile(path, []byte("package pages\n"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

// Every template the picker can offer has to actually produce a document, or a
// card creates nothing and reports an error the user cannot act on.
func TestDocumentForEveryPickerChoice(t *testing.T) {
	choices := []NewPageChoice{
		{Name: "p", Kind: NewPageBlank},
		{Name: "p", Kind: NewPageBlankDialog},
	}
	for _, tmpl := range pagetemplates.All() {
		choices = append(choices, NewPageChoice{Name: "p", Kind: NewPageTemplate, TemplateID: tmpl.ID})
	}
	for _, ch := range choices {
		name := ch.TemplateID
		if name == "" {
			name = "blank"
		}
		t.Run(name, func(t *testing.T) {
			doc, bindID, err := documentFor(ch, "sample_page")
			if err != nil {
				t.Fatalf("documentFor: %v", err)
			}
			if doc == nil {
				t.Fatal("nil document")
			}
			if ch.Kind == NewPageTemplate {
				if len(doc.Root.Children) == 0 {
					t.Error("a template produced a document with no widgets")
				}
				tmpl, _ := pagetemplates.Get(ch.TemplateID)
				if len(tmpl.Slots) > 0 && bindID == "" {
					t.Error("a template with slots offered no node to bind, so " +
						"\"Create + connect data\" would do nothing")
				}
			}
		})
	}
}

// An unknown template ID must be reported, not turned into a blank page — a
// silently blank page looks like the template is broken.
func TestDocumentForRejectsAnUnknownTemplate(t *testing.T) {
	if _, _, err := documentFor(NewPageChoice{
		Name: "p", Kind: NewPageTemplate, TemplateID: "no-such-template",
	}, "p"); err == nil {
		t.Error("an unknown template ID silently produced a document")
	}
}

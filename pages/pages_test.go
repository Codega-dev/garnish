// Package pages_test exercises every page's .glimmer.go source as a
// round-trippable garnish document — proving each one is dogfood-openable.
package pages_test

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/projectwidgets"
	_ "example.com/garnish/pages" // import for side effect: registers page builders
)

type pageCase struct {
	name     string
	path     string // relative to the pages/ directory
	rootType string // expected receiver type name
}

var allPages = []pageCase{
	{name: "main_page", path: "main_page.glimmer.go", rootType: "MainPage"},
	{name: "designer", path: "designer.glimmer.go", rootType: "Designer"},
	{name: "uml", path: "uml.glimmer.go", rootType: "Uml"},
	{name: "files", path: "files.glimmer.go", rootType: "Files"},
	{name: "models", path: "models.glimmer.go", rootType: "Models"},
	{name: "settings", path: "settings.glimmer.go", rootType: "Settings"},
	{name: "wiki", path: "wiki.glimmer.go", rootType: "Wiki"},
	{name: "access_add_people", path: "access_add_people.glimmer.go", rootType: "AccessAddPeople"},
	{name: "access_check", path: "access_check.glimmer.go", rootType: "AccessCheck"},
	{name: "access_person", path: "access_person.glimmer.go", rootType: "AccessPerson"},
	{name: "access_people", path: "access_people.glimmer.go", rootType: "AccessPeople"},
	{name: "access_roles", path: "access_roles.glimmer.go", rootType: "AccessRoles"},
	{name: "access_role_editor", path: "access_role_editor.glimmer.go", rootType: "AccessRoleEditor"},
}

// TestPages_GoreadParses: each .glimmer.go file must be parseable by goread,
// otherwise garnish can't open it for editing.
func TestPages_GoreadParses(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	for _, p := range allPages {
		t.Run(p.name, func(t *testing.T) {
			doc, err := goread.Parse(p.path, reg)
			if err != nil {
				t.Fatalf("goread.Parse(%s): %v", p.path, err)
			}
			if doc == nil || doc.Root.Type != p.rootType {
				t.Fatalf("%s: root type got %q want %q", p.path, doc.Root.Type, p.rootType)
			}
		})
	}
}

// TestPages_GowriteNoOpStable: a parse → write round-trip must be
// byte-identical to the source.
func TestPages_GowriteNoOpStable(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	for _, p := range allPages {
		t.Run(p.name, func(t *testing.T) {
			doc, err := goread.Parse(p.path, reg)
			if err != nil {
				t.Fatalf("goread.Parse: %v", err)
			}
			out, err := gowrite.Build(p.path, doc, reg, "pages")
			if err != nil {
				t.Fatalf("gowrite.Build: %v", err)
			}
			original, err := os.ReadFile(p.path)
			if err != nil {
				t.Fatalf("read original: %v", err)
			}
			norm := func(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")) }
			if string(norm(out)) == string(norm(original)) {
				return
			}
			// A deliberate emitter change (a new spacing form, a renamed dataset
			// var) makes every checked-in page disagree at once, and hand-patching
			// them invites transcription errors in files the designer owns.
			// GARNISH_UPDATE_PAGES=1 rewrites them the way saving in the app
			// would; review the diff like any other change.
			if os.Getenv("GARNISH_UPDATE_PAGES") != "" {
				if err := os.WriteFile(p.path, out, 0o644); err != nil {
					t.Fatalf("update %s: %v", p.path, err)
				}
				t.Logf("updated %s", p.path)
				return
			}
			t.Errorf("%s: no-op save produced a diff (GARNISH_UPDATE_PAGES=1 to accept):\n--- want ---\n%s\n--- got ---\n%s",
				p.path, original, out)
		})
	}
}

// TestPages_ParseRoundTripsToTemp writes each page to a temp file via gowrite
// (using the original as the splice base) and re-parses to confirm the
// round-trip is structurally stable.
func TestPages_ParseRoundTripsToTemp(t *testing.T) {
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	for _, p := range allPages {
		t.Run(p.name, func(t *testing.T) {
			doc, err := goread.Parse(p.path, reg)
			if err != nil {
				t.Fatalf("initial parse: %v", err)
			}
			tmp := filepath.Join(t.TempDir(), filepath.Base(p.path))
			if data, err := os.ReadFile(p.path); err == nil {
				_ = os.WriteFile(tmp, data, 0o644)
			}
			// The page's own .go file goes along: goread looks a bare
			// constructor up in the package beside the file it reads.
			sibling := strings.TrimSuffix(p.path, ".glimmer.go") + ".go"
			if data, err := os.ReadFile(sibling); err == nil {
				_ = os.WriteFile(filepath.Join(filepath.Dir(tmp), sibling), data, 0o644)
			}
			out, err := gowrite.Build(tmp, doc, reg, "pages")
			if err != nil {
				t.Fatalf("gowrite.Build: %v", err)
			}
			if err := os.WriteFile(tmp, out, 0o644); err != nil {
				t.Fatalf("write tmp: %v", err)
			}
			doc2, err := goread.Parse(tmp, reg)
			if err != nil {
				t.Fatalf("re-parse: %v", err)
			}
			if got := nodeCount(&doc2.Root); got != nodeCount(&doc.Root) {
				t.Errorf("%s: node count diverged after round-trip: got %d, want %d",
					p.path, got, nodeCount(&doc.Root))
			}
		})
	}
}

func nodeCount(n *models.NodeJSON) int {
	c := 1
	for i := range n.Children {
		c += nodeCount(&n.Children[i])
	}
	return c
}

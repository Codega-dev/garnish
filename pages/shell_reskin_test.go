package pages

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"example.com/garnish/app/catalog"
	"example.com/garnish/app/models"
	"example.com/garnish/app/models/goread"
	"example.com/garnish/app/models/gowrite"
	"example.com/garnish/app/nodeops"
	"example.com/garnish/app/projectwidgets"
)

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

// parseGlimmerSource writes src as main_widget.glimmer.go (goread derives
// the Build receiver from the filename) and parses it like the designer.
func parseGlimmerSource(t *testing.T, src string) (*models.Document, *catalog.Registry) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "main_widget.glimmer.go")
	if err := os.WriteFile(path, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("parse: %v\n%s", err, src)
	}
	return doc, reg
}

// emitAndReparse is the designer save path: gowrite the document over the
// original source, then read the written file back.
func emitAndReparse(t *testing.T, orig string, doc *models.Document, reg *catalog.Registry) (string, *models.Document) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "main_widget.glimmer.go")
	if err := os.WriteFile(path, []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	out, err := gowrite.Build(path, doc, reg, "pages")
	if err != nil {
		t.Fatalf("gowrite.Build: %v", err)
	}
	if err := os.WriteFile(path, out, 0o644); err != nil {
		t.Fatal(err)
	}
	doc2, err := goread.Parse(path, reg)
	if err != nil {
		t.Fatalf("re-parse: %v\n--- src ---\n%s", err, out)
	}
	return string(out), doc2
}

// parseLegacyDoc parses a legacy (pre-AppShell) scaffold source.
func parseLegacyDoc(t *testing.T, src string) *models.Document {
	t.Helper()
	doc, _ := parseGlimmerSource(t, src)
	return doc
}

// selectWires maps nav-button sender ID to its Select arg for wires aimed
// at the given stack.
func selectWires(doc *models.Document, stackID string) map[string]int {
	out := map[string]int{}
	for _, w := range doc.Wires {
		if w.ReceiverID != stackID || w.Method != "Select" || len(w.Args) != 1 {
			continue
		}
		if n, ok := w.Args[0].Value.(int); ok {
			out[w.SenderID] = n
		}
	}
	return out
}

// shellPageList is the AppShell's pages: its children carrying a page title.
func shellPageList(t *testing.T, doc *models.Document) []mainShellPage {
	t.Helper()
	shell := findAppShell(&doc.Root)
	if shell == nil {
		t.Fatalf("document has no AppShell node")
	}
	var out []mainShellPage
	for _, c := range shell.Children {
		title, ok := c.Props["pageTitle"].(string)
		if !ok {
			continue
		}
		icon, _ := c.Props["pageIcon"].(string)
		out = append(out, mainShellPage{ID: c.ID, Title: title, Icon: icon})
	}
	return out
}

// pageBadgeList is each page's count badge in page order (the per-page
// `pageBadge` prop), trailing zeros trimmed.
func pageBadgeList(t *testing.T, doc *models.Document) []int {
	t.Helper()
	shell := findAppShell(&doc.Root)
	if shell == nil {
		t.Fatalf("document has no AppShell node")
	}
	var out []int
	for _, c := range shell.Children {
		if _, ok := c.Props["pageTitle"].(string); !ok {
			continue
		}
		n := 0
		switch v := c.Props["pageBadge"].(type) {
		case int:
			n = v
		case float64:
			n = int(v)
		}
		out = append(out, n)
	}
	for len(out) > 0 && out[len(out)-1] == 0 {
		out = out[:len(out)-1]
	}
	return out
}

// hasLegacyChrome reports a TabView, StackedWidget or Drawer anywhere under n.
func hasLegacyChrome(n *models.NodeJSON) bool {
	switch n.Type {
	case "TabView", "StackedWidget", "Drawer":
		return true
	}
	for i := range n.Children {
		if hasLegacyChrome(&n.Children[i]) {
			return true
		}
	}
	return false
}

// TestMigrateLegacyRoots converts each legacy root a project could hold — a
// TabView rail, a TabView with top tabs, a temporary Drawer — to an
// AppShell root once: the page nodes keep their ids, titles and icons, the
// TabView badge counts and bindings move onto the AppShell, and the result
// survives a designer save.
func TestMigrateLegacyRoots(t *testing.T) {
	cases := []struct {
		name   string
		src    string
		badges bool // tab hosts carry badge counts
	}{
		{"tabview-rail", legacyRailSrc, true},
		{"tabview-top-tabs", legacyTopTabsSrc, true},
		{"drawer", legacyDrawerSrc, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			doc, reg := parseGlimmerSource(t, c.src)
			if findAppShell(&doc.Root) != nil {
				t.Fatal("legacy fixture already holds an AppShell")
			}
			pages, hostID, _ := extractShellPages(&doc.Root, doc.Wires)
			if len(pages) != 2 {
				t.Fatalf("legacy pages = %d, want 2", len(pages))
			}
			var want []mainShellPage
			for _, p := range pages {
				if p.Title == "" || p.Icon == "" {
					t.Fatalf("legacy page %s lost its title/icon before migration: %+v", p.Node.ID, p)
				}
				want = append(want, mainShellPage{ID: p.Node.ID, Title: p.Title, Icon: p.Icon})
			}
			if c.badges {
				host := findNodeByID(&doc.Root, hostID)
				nodeops.SetTabBadges(host, []int{3, 0})
				doc.RecordBindings = append(doc.RecordBindings, models.RecordBinding{
					Target: hostID,
					Fields: []models.RecordFieldBinding{
						{Target: hostID, Column: "unread", Field: "TabBadgeCount", TabIndex: 0},
						{Target: hostID, Column: "queued", Field: "TabBadgeCount", TabIndex: 1},
					},
				})
			}

			if err := MigrateRootShell(doc, models.LayoutRailName(), reg); err != nil {
				t.Fatalf("MigrateRootShell: %v", err)
			}
			if hasLegacyChrome(&doc.Root) {
				t.Error("legacy chrome survived the migration")
			}
			shell := findAppShell(&doc.Root)
			if shell == nil {
				t.Fatal("no AppShell after migration")
			}
			if got, _ := shell.Props["VariantName"].(string); got != models.LayoutRailName() {
				t.Errorf("VariantName = %q, want %q", got, models.LayoutRailName())
			}
			if got := shellPageList(t, doc); !reflect.DeepEqual(got, want) {
				t.Errorf("pages = %+v, want %+v", got, want)
			}
			if findNodeByID(&doc.Root, "main-alert") == nil {
				t.Error("the root alert strip was dropped with the old chrome")
			}
			if c.badges {
				if got := pageBadgeList(t, doc); !reflect.DeepEqual(got, []int{3}) {
					t.Errorf("page badges = %v, want [3]", got)
				}
				for i, f := range doc.RecordBindings[0].Fields {
					if f.Target != shell.ID || f.Field != "PageBadgeCount" || f.TabIndex != i {
						t.Errorf("badge binding %d = %+v, want PageBadgeCount on %s page %d", i, f, shell.ID, i)
					}
				}
			}

			// A designer save keeps it: the emitted source is an AppShell
			// wearing the variant, and reading it back yields the same pages.
			out, doc2 := emitAndReparse(t, c.src, doc, reg)
			for _, w := range []string{"inputs.NewAppShell(", `"AppShell", "Rail")`, ".AddPage("} {
				if !strings.Contains(out, w) {
					t.Errorf("emitted source missing %q:\n%s", w, out)
				}
			}
			if strings.Contains(out, "NewTabView") || strings.Contains(out, "NewDrawer") {
				t.Errorf("emitted source still builds legacy chrome:\n%s", out)
			}
			if got := shellPageList(t, doc2); !reflect.DeepEqual(got, want) {
				t.Errorf("pages after save = %+v, want %+v", got, want)
			}
			if c.badges {
				if got := pageBadgeList(t, doc2); !reflect.DeepEqual(got, []int{3}) {
					t.Errorf("page badges after save = %v, want [3]", got)
				}
				if !strings.Contains(out, ".SetPageBadgeCount(0, 3)") {
					t.Errorf("emitted source lost the badge count:\n%s", out)
				}
			}
			if again := MigrateRootShell(doc2, models.LayoutRailName(), reg); again != nil {
				t.Errorf("second migration: %v", again)
			}
			if got := shellPageList(t, doc2); !reflect.DeepEqual(got, want) {
				t.Errorf("a second migration changed the pages: %+v", got)
			}
		})
	}
}

// threePageDoc parses the rail scaffold and adds a third page plus a wire
// between two pages' widgets, so a re-skin has ids and wires to keep.
func threePageDoc(t *testing.T) (string, *models.Document, *catalog.Registry) {
	t.Helper()
	src := shellGlimmerTemplate(models.LayoutRailName(), nil)
	doc, reg := parseGlimmerSource(t, src)
	shell := findAppShell(&doc.Root)
	if shell == nil {
		t.Fatal("scaffold has no AppShell")
	}
	home := findNodeByID(&doc.Root, "home-page")
	home.Children = append(home.Children, models.NodeJSON{ID: "go-settings", Type: "Button", Props: map[string]interface{}{"text": "Go"}})
	shell.Children = append(shell.Children, models.NodeJSON{
		ID: "extra-page", Type: "Container",
		Props: map[string]interface{}{"pageTitle": "Extra", "pageIcon": "info"},
	})
	doc.Wires = append(doc.Wires, models.Wire{
		SenderID: "go-settings", SenderType: "*inputs.Button", SignalName: "Clicked",
		ReceiverID: "settings-page-label", ReceiverType: "*inputs.Label", Method: "SetText",
		Args: []models.Arg{{Type: "string", Value: "hi"}},
	})
	return src, doc, reg
}

// TestReskinEveryPair re-skins a three-page project from every variant to
// every other (and itself): the variant lands where the emit path reads it,
// and the page node ids, titles, icons and wires are untouched.
func TestReskinEveryPair(t *testing.T) {
	variants := models.AppShellVariants()
	for _, from := range variants {
		for _, to := range variants {
			t.Run(from.Kind+"->"+to.Kind, func(t *testing.T) {
				src, doc, reg := threePageDoc(t)
				if err := ReskinRootShell(doc, from.Kind, reg); err != nil {
					t.Fatal(err)
				}
				wantPages := shellPageList(t, doc)
				if len(wantPages) != 3 {
					t.Fatalf("pages = %+v, want 3", wantPages)
				}
				wantWires := append([]models.Wire(nil), doc.Wires...)

				if err := ReskinRootShell(doc, to.Kind, reg); err != nil {
					t.Fatal(err)
				}
				shell := findAppShell(&doc.Root)
				if got, _ := shell.Props["VariantName"].(string); got != to.Kind {
					t.Errorf("VariantName = %q, want %q", got, to.Kind)
				}
				if got := shellPageList(t, doc); !reflect.DeepEqual(got, wantPages) {
					t.Errorf("pages = %+v, want %+v", got, wantPages)
				}
				if !reflect.DeepEqual(doc.Wires, wantWires) {
					t.Errorf("wires changed: %+v, want %+v", doc.Wires, wantWires)
				}

				// The change reaches the emitted source, and the file reads
				// back as the new variant over the same pages and wires.
				out, doc2 := emitAndReparse(t, src, doc, reg)
				if want := `catalog.ApplyVariant(main_shell, "AppShell", "` + to.Kind + `")`; !strings.Contains(out, want) {
					t.Errorf("emitted source missing %q:\n%s", want, out)
				}
				if got := models.DetectMainWidgetLayout(&doc2.Root); got != to.Kind {
					t.Errorf("layout after save = %q, want %q", got, to.Kind)
				}
				if got := shellPageList(t, doc2); !reflect.DeepEqual(got, wantPages) {
					t.Errorf("pages after save = %+v, want %+v", got, wantPages)
				}
				if len(doc2.Wires) != len(wantWires) {
					t.Errorf("wires after save = %d, want %d", len(doc2.Wires), len(wantWires))
				}
			})
		}
	}
}

// parseMainPageDoc parses the dogfood main_page.glimmer.go the way the
// designer would open it: project widgets registered so the New<Page>()
// constructors resolve.
func parseMainPageDoc(t *testing.T) *models.Document {
	t.Helper()
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	doc, err := goread.Parse("main_page.glimmer.go", reg)
	if err != nil {
		t.Fatalf("parse main_page.glimmer.go: %v", err)
	}
	return doc
}

// mainShellPage is one page of main-shell as the parsed document holds it.
type mainShellPage struct{ ID, Title, Icon string }

// mainShellPages lists main-shell's pages in order: its children that carry a
// page title. The chrome-area children (Brand, Header, Actions) are not pages.
func mainShellPages(t *testing.T, doc *models.Document) []mainShellPage {
	t.Helper()
	host := findNodeByID(&doc.Root, "main-shell")
	if host == nil || host.Type != "AppShell" {
		t.Fatalf("page host = %v, want the main-shell AppShell", host)
	}
	var out []mainShellPage
	for _, c := range host.Children {
		title, ok := c.Props["pageTitle"].(string)
		if !ok {
			continue
		}
		icon, _ := c.Props["pageIcon"].(string)
		out = append(out, mainShellPage{ID: c.ID, Title: title, Icon: icon})
	}
	return out
}

// switchMainShellNav is the Nav switch the inspector's Navigation picker
// makes: it sets main-shell's Nav, emits the page and re-parses it like the
// designer save path.
func switchMainShellNav(t *testing.T, doc *models.Document, nav string) *models.Document {
	t.Helper()
	reg := catalog.New()
	projectwidgets.RegisterAll(reg)
	findNodeByID(&doc.Root, "main-shell").Props["Nav"] = nav
	tmp := filepath.Join(t.TempDir(), "main_page.glimmer.go")
	if data, err := os.ReadFile("main_page.glimmer.go"); err == nil {
		os.WriteFile(tmp, data, 0o644)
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
		t.Fatalf("re-parse main_page after Nav=%s: %v\n--- src ---\n%s", nav, err, out)
	}
	return doc2
}

// TestReskin_MainPageExtractsPages proves the dogfood shell feeds the page
// list: the host is the main-shell AppShell and every page (including the
// wrapped Tickets/Plugins containers and the empty-title Plugins page) is a
// shell page with its title and icon.
func TestReskin_MainPageExtractsPages(t *testing.T) {
	doc := parseMainPageDoc(t)
	pages := mainShellPages(t, doc)
	if len(pages) != 17 {
		t.Fatalf("main-shell holds %d pages, want 17: %v", len(pages), pages)
	}
	for _, want := range []string{"designer", "uml", "files"} {
		found := false
		for _, p := range pages {
			if p.ID == want {
				found = true
			}
		}
		if !found {
			t.Errorf("page %q missing from extraction (got %v)", want, pages)
		}
	}
	// The empty-title Plugins page extracts verbatim: "no title" is user
	// data (the canvas renders it blank), not a gap to fill with the child
	// ID — a transplant must never rename a page.
	for _, p := range pages {
		if p.ID == "Container2" && (p.Title != "" || p.Icon != "extension") {
			t.Errorf("Plugins page = %+v, want an empty title and the extension icon", p)
		}
	}
	// The chrome (project button, search, voice, avatar) is in the areas,
	// never a page.
	for _, p := range pages {
		if len(p.ID) > 6 && p.ID[:6] == "topbar" {
			t.Errorf("chrome widget %q extracted as a page", p.ID)
		}
	}
}

// TestReskin_MainPageRailToSidebar_PreservesPages carries the dogfood page
// set (IDs, titles, icons, subtrees) into the Sidebar chrome: the Nav switch
// keeps every page and the chrome areas' children.
func TestReskin_MainPageRailToSidebar_PreservesPages(t *testing.T) {
	doc := parseMainPageDoc(t)
	before := mainShellPages(t, doc)

	doc2 := switchMainShellNav(t, doc, "ShellSidebar")
	if got := mainShellPages(t, doc2); !reflect.DeepEqual(got, before) {
		t.Fatalf("pages after the switch = %v, want %v", got, before)
	}
	if got := findNodeByID(&doc2.Root, "main-shell").Props["Nav"]; got != "ShellSidebar" {
		t.Errorf("Nav = %v, want ShellSidebar", got)
	}
	if findNodeByID(&doc2.Root, topBarProjectID) == nil {
		t.Error("the Brand button was lost in the switch")
	}
}

// TestReskin_MainPageRailToTopTabs_PreservesLabels carries the dogfood rail
// into the Top Tabs chrome with every title intact, including "" (the
// empty-title Plugins page): a switch must never rename a page.
func TestReskin_MainPageRailToTopTabs_PreservesLabels(t *testing.T) {
	doc := parseMainPageDoc(t)
	var want []string
	for _, p := range mainShellPages(t, doc) {
		want = append(want, p.Title)
	}

	doc2 := switchMainShellNav(t, doc, "ShellTopTabs")
	var got []string
	for _, p := range mainShellPages(t, doc2) {
		got = append(got, p.Title)
	}
	if !equalStrings(got, want) {
		t.Errorf("titles after the switch = %v, want %v", got, want)
	}
}

// TestReskin_MainPageEmitRoundTrip proves a main_page with another chrome
// saves: emit the Sidebar switch and re-parse it like the designer save path,
// the live shell's pages unchanged.
func TestReskin_MainPageEmitRoundTrip(t *testing.T) {
	doc := parseMainPageDoc(t)
	var want []string
	for _, p := range mainShellPages(t, doc) {
		want = append(want, p.ID)
	}

	doc2 := switchMainShellNav(t, doc, "ShellSidebar")
	var got []string
	for _, p := range mainShellPages(t, doc2) {
		got = append(got, p.ID)
	}
	if !equalStrings(got, want) {
		t.Errorf("pages after emit round-trip = %v, want %v", got, want)
	}
}
